//go:build integration

package session

import (
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/bouncertest"

	"github.com/rnocx/irkki/internal/irc"
)

func TestLiveBouncer(t *testing.T) {
	for _, kind := range []string{"soju", "znc"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			checkBouncer(t, kind)
		})
	}
}

func checkBouncer(t *testing.T, kind string) {
	peers := []*fakeServer{newFakeServer(t, ""), newFakeServer(t, "")}
	ports := make([]int, len(peers))
	for i, s := range peers {
		ports[i] = s.ln.Addr().(*net.TCPAddr).Port
		s.mu.Lock()
		s.onLine = func(s *fakeServer, line string) {
			if strings.HasPrefix(line, "USER ") {
				s.send(":irc.test 005 tester CHANTYPES=# PREFIX=(ov)@+ :supported")
				s.send(":irc.test 422 tester :No MOTD")
				s.send("PING :registered")
			}
		}
		s.mu.Unlock()
	}
	p, password := bouncertest.Start(t, kind, ports...)
	m := NewManager()
	defer m.Shutdown()
	m.Lock()
	parent := m.Connect(p, password, "")
	m.Unlock()
	defer func() {
		if t.Failed() {
			m.Lock()
			defer m.Unlock()
			for _, n := range append(m.Children(parent), parent) {
				t.Log(n.ID, n.Status, entries(n, "Server"), entries(n, "#go"))
			}
			for _, s := range peers {
				s.mu.Lock()
				t.Log(s.lines)
				s.mu.Unlock()
			}
		}
	}()
	waitFor(t, m, "account", func() bool { return parent.Ready })
	change := func(send func(func(error))) {
		t.Helper()
		result := make(chan error, 1)
		m.Update(func() { send(func(err error) { result <- err }) })
		select {
		case err := <-result:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("no reply to network change")
		}
	}
	spec := func(i int) irc.BouncerNetwork {
		return irc.BouncerNetwork{Name: fmt.Sprintf("net%d", i), Host: "127.0.0.1", Port: ports[i], Nickname: "tester"}
	}
	if kind == "soju" {
		for i := range peers {
			change(func(done func(error)) { parent.AddUpstream(spec(i), done) })
		}
	}
	waitFor(t, m, "upstream registration", func() bool { return peers[0].received("PONG") && peers[1].received("PONG") })
	m.Update(parent.Discover)
	var children []*Network
	waitFor(t, m, "both bound networks", func() bool {
		rows := parent.Upstreams()
		if len(rows) != 2 || parent.disco.token != "" {
			return false
		}
		for i, row := range rows {
			if row.Name != spec(i).Name || row.Child == nil || !row.Child.Ready || row.State != "connected" {
				return false
			}
		}
		children = []*Network{rows[0].Child, rows[1].Child}
		return true
	})
	for i, n := range children {
		var client Client
		m.Update(func() { client = n.Client })
		if err := client.Join("#go"); err != nil {
			t.Fatal(err)
		}
		waitFor(t, m, "roster", func() bool { return len(n.State.Roster.Members("#go")) == 3 })
		peers[i].send(fmt.Sprintf(":bob!b@h PRIVMSG #go :incoming %d", i))
		peers[i].send(fmt.Sprintf(":bob!b@h PRIVMSG tester :private %d", i))
		if _, err := client.SendChat("#go", fmt.Sprintf("outgoing %d", i), false); err != nil {
			t.Fatal(err)
		}
		waitFor(t, m, "chat in both directions", func() bool {
			return strings.Contains(entries(n, "#go"), fmt.Sprintf("incoming %d", i)) &&
				strings.Contains(entries(n, "bob"), fmt.Sprintf("private %d", i)) &&
				peers[i].received(fmt.Sprintf("PRIVMSG #go :outgoing %d", i))
		})
	}
	if kind == "soju" {
		u := spec(1)
		m.Update(func() { u.ID = children[1].Profile.NetworkID })
		u.Name = "renamed"
		change(func(done func(error)) { parent.ChangeUpstream(u, done) })
		waitFor(t, m, "rename", func() bool { return children[1].Profile.Name == "Local / renamed" })
		change(func(done func(error)) { parent.RemoveUpstream(u.ID, done) })
	} else {
		// Simulate an administrator removing a network outside Irkki.
		// ListNetworks must reconcile the old children on refresh.
		var control *irc.Client
		m.Update(func() { control = parent.IRC })
		if err := control.Privmsg("*status", "DelNetwork net1"); err != nil {
			t.Fatal(err)
		}
		m.Update(parent.Discover)
	}
	waitFor(t, m, "removal", func() bool { return len(m.Children(parent)) == 1 && m.Children(parent)[0] == children[0] })
	m.Lock()
	for i, n := range children {
		if strings.Contains(entries(n, "#go"), fmt.Sprintf("incoming %d", 1-i)) || strings.Contains(entries(n, "bob"), fmt.Sprintf("private %d", 1-i)) {
			t.Error("cross-network chat")
		}
	}
	if strings.Contains(entries(parent, "#go"), "incoming") || strings.Contains(entries(parent, "bob"), "private") {
		t.Error("chat leaked into control connection")
	}
	parent.UserDisconnect()
	for _, n := range children {
		if n.Ready || n.Client != nil {
			t.Error("child left connected")
		}
	}
	m.Unlock()
	peers[0].send(":bob!b@h PRIVMSG #go :offline message")
	peers[0].send("PING :stored")
	waitFor(t, m, "upstream to process offline chat", func() bool { return peers[0].count("PONG") >= 2 })
	m.Update(parent.Reconnect)
	waitFor(t, m, "buffered message after reconnect", func() bool {
		return children[0].Ready && strings.Contains(entries(children[0], "#go"), "offline message")
	})
	m.Update(func() {
		if got := entries(children[0], "#go"); strings.Count(got, "incoming 0") != 1 || strings.Count(got, "offline message") != 1 {
			t.Errorf("duplicate or missing lines after reconnect: %s", got)
		}
	})

	// Rejected credentials must stop even an auto-reconnecting profile.
	p.Reconnect = true
	m.Update(func() { m.Connect(p, "wrong-password", "") })
	waitFor(t, m, "authentication rejection", func() bool { return parent.Phase() != PhaseConnecting })
	m.Update(func() {
		if parent.Phase() != PhaseOffline || !strings.Contains(parent.Status, "Authentication failed") {
			t.Errorf("after invalid login: %s", parent.Status)
		}
	})
}
