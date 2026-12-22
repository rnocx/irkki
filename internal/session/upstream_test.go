package session

import (
	"bufio"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
)

const sojuCaps = "sasl batch soju.im/bouncer-networks soju.im/bouncer-networks-notify"

// sojuFake answers the listing and the network changes of a soju account.
func sojuFake(t *testing.T, list ...string) (*fakeServer, *[]string) {
	srv := newFakeServer(t, sojuCaps)
	networks := &[]string{}
	*networks = list
	srv.mu.Lock()
	srv.onLine = func(s *fakeServer, line string) {
		f := strings.Fields(line)
		switch {
		case line == "BOUNCER LISTNETWORKS":
			s.mu.Lock()
			rows := append([]string(nil), *networks...)
			s.mu.Unlock()
			for _, row := range rows {
				s.send(":irc.test BOUNCER NETWORK " + row)
			}
		case strings.HasPrefix(line, "BOUNCER ADDNETWORK"):
			if strings.Contains(line, "name=bad") {
				s.send(":irc.test FAIL BOUNCER INVALID_ATTRIBUTE ADDNETWORK * host :Invalid host")
				return
			}
			s.send(":irc.test BOUNCER NETWORK 9 name=New;state=connecting;host=irc.new.test")
			s.send(":irc.test BOUNCER ADDNETWORK 9")
		case strings.HasPrefix(line, "BOUNCER CHANGENETWORK"):
			s.send(":irc.test BOUNCER NETWORK " + f[2] + " name=Renamed")
			s.send(":irc.test BOUNCER CHANGENETWORK " + f[2])
		case strings.HasPrefix(line, "BOUNCER DELNETWORK"):
			if f[2] == "404" {
				s.send(":irc.test FAIL BOUNCER INVALID_NETID DELNETWORK 404 :Invalid network ID")
				return
			}
			s.send(":irc.test BOUNCER DELNETWORK " + f[2])
		}
	}
	srv.mu.Unlock()
	return srv, networks
}

func connectSoju(t *testing.T, srv *fakeServer, kind string) (*Manager, *Network) {
	t.Helper()
	m := NewManager()
	p := testProfile(srv)
	p.Bouncer, p.Channels, p.SASLUser = kind, nil, "u"
	m.Lock()
	parent := m.Connect(p, "secret", "")
	m.Unlock()
	t.Cleanup(m.Shutdown)
	return m, parent
}

func TestSojuNetworkManagement(t *testing.T) {
	srv, _ := sojuFake(t, "7 name=Libera;state=connected;host=irc.libera.chat;port=6697;nickname=tester")
	m, parent := connectSoju(t, srv, "soju")
	waitFor(t, m, "first listing", func() bool {
		return len(m.Children(parent)) == 1 && parent.disco.seen == nil && parent.CanManageNetworks()
	})

	// A change notification names only what changed.
	m.Lock()
	parent.bouncerMessage(mustParse(t, ":irc.test BOUNCER NETWORK 7 state=disconnected;error=no\\sroute"))
	d, _ := parent.Upstream("7")
	if d.Name != "Libera" || d.Host != "irc.libera.chat" || d.Port != 6697 || d.Nickname != "tester" || d.State != "disconnected" || d.Error != "no route" {
		t.Errorf("partial update lost attributes: %+v", d)
	}
	if got := m.Network("t1/soju/7").Profile.Name; got != "Test / Libera" {
		t.Errorf("child renamed by a state change: %q", got)
	}
	m.Unlock()

	results := make(chan error, 8)
	done := func(err error) { results <- err }
	do := func(fn func()) error {
		m.Lock()
		fn()
		m.Unlock()
		return <-results
	}

	err := do(func() { parent.AddUpstream(irc.BouncerNetwork{Name: "bad", Host: "x", Port: 1}, done) })
	if err == nil || !strings.Contains(err.Error(), "Invalid host") {
		t.Errorf("FAIL BOUNCER not reported: %v", err)
	}
	if err := do(func() {
		parent.AddUpstream(irc.BouncerNetwork{Name: "New", Host: "irc.new.test", Port: 6697, TLS: true}, done)
	}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, m, "added child", func() bool { return m.Network("t1/soju/9") != nil })
	if err := do(func() {
		parent.ChangeUpstream(irc.BouncerNetwork{ID: "7", Name: "Renamed", Host: "irc.libera.chat", Port: 6697, TLS: true, Clear: []string{"nickname"}}, done)
	}); err != nil {
		t.Fatal(err)
	}
	if !srv.received("BOUNCER CHANGENETWORK 7 :host=irc.libera.chat;name=Renamed;nickname=;port=6697;tls=1") {
		t.Errorf("change not sent as expected: %v", srv.lines)
	}
	waitFor(t, m, "rename", func() bool { return m.Network("t1/soju/7").Profile.Name == "Test / Renamed" })

	err = do(func() { parent.RemoveUpstream("404", done) })
	if err == nil || !strings.Contains(err.Error(), "INVALID_NETID") {
		t.Errorf("delete failure: %v", err)
	}
	if err := do(func() { parent.RemoveUpstream("9", done) }); err != nil {
		t.Fatal(err)
	}
	m.Lock()
	defer m.Unlock()
	if m.Network("t1/soju/9") != nil {
		t.Error("deleted network still listed")
	}
	if _, ok := parent.Upstream("9"); ok {
		t.Error("deleted network still discovered")
	}
	if !strings.Contains(entries(parent, "Server"), "soju refused DELNETWORK") {
		t.Errorf("failure not noted: %q", entries(parent, "Server"))
	}
}

func TestSojuRequestFailsWhenDisconnected(t *testing.T) {
	srv := newFakeServer(t, sojuCaps)
	m, parent := connectSoju(t, srv, "soju")
	waitFor(t, m, "ready", func() bool { return parent.CanManageNetworks() })
	var got []error
	m.Lock()
	defer m.Unlock()
	parent.RemoveUpstream("1", func(err error) { got = append(got, err) })
	parent.Disconnect()
	parent.AddUpstream(irc.BouncerNetwork{}, func(err error) { got = append(got, err) })
	if len(got) != 2 || got[0] == nil || got[1] == nil {
		t.Errorf("pending requests must fail: %v", got)
	}
}

func TestSojuListingPrunesRemovedNetworksAndChildrenReattach(t *testing.T) {
	srv, networks := sojuFake(t, "7 name=Libera", "8 name=OFTC")
	m, parent := connectSoju(t, srv, "soju")
	waitFor(t, m, "children", func() bool { return len(m.Children(parent)) == 2 && parent.disco.seen == nil })

	m.Lock()
	child := m.Network("t1/soju/7")
	child.UserDisconnect()
	if child.Listed() {
		t.Error("a detached network stays in the sidebar")
	}
	ups := parent.Upstreams()
	if len(ups) != 2 || ups[0].Name != "Libera" || ups[0].Child != child {
		t.Fatalf("upstreams: %+v", ups)
	}
	parent.AttachUpstream("7")
	if child.userOff || child.Phase() == PhaseOffline {
		t.Error("attach did not connect the child")
	}
	m.Unlock()

	srv.mu.Lock()
	*networks = (*networks)[:1]
	srv.mu.Unlock()
	m.Lock()
	parent.Discover()
	m.Unlock()
	waitFor(t, m, "prune", func() bool { return m.Network("t1/soju/8") == nil })
	m.Lock()
	defer m.Unlock()
	if m.Network("t1/soju/7") == nil || len(parent.Upstreams()) != 1 {
		t.Errorf("kept network lost: %+v", parent.Upstreams())
	}
}

func TestChangedBouncerAccountDropsChildren(t *testing.T) {
	srv, _ := sojuFake(t, "7 name=Libera")
	m, parent := connectSoju(t, srv, "soju")
	waitFor(t, m, "child", func() bool { return len(m.Children(parent)) == 1 })
	m.Lock()
	defer m.Unlock()
	p := parent.Profile
	p.SASLUser = "other"
	m.Connect(p, "secret", "")
	if len(m.Children(parent)) != 0 {
		t.Error("networks of the old account kept")
	}
}

func TestDirectProfileDetectsSoju(t *testing.T) {
	srv, _ := sojuFake(t, "7 name=Libera")
	m, parent := connectSoju(t, srv, "")
	waitFor(t, m, "child", func() bool { return len(m.Children(parent)) == 1 })
	m.Lock()
	defer m.Unlock()
	c := m.Network("t1/soju/7")
	if parent.BouncerKind() != "soju" || parent.Profile.Bouncer != "" || c == nil || c.Profile.Bouncer != "soju" {
		t.Errorf("detection: kind=%q profile=%q", parent.BouncerKind(), parent.Profile.Bouncer)
	}
}

// zncFake is a ZNC that takes any number of logins and records their lines.
type zncFake struct {
	mu    sync.Mutex
	lines map[string][]string // by the user part of PASS
}

func (z *zncFake) got(login, line string) bool {
	z.mu.Lock()
	defer z.mu.Unlock()
	for _, l := range z.lines[login] {
		if l == line {
			return true
		}
	}
	return false
}

func (z *zncFake) serve(conn net.Conn) {
	defer conn.Close()
	send := func(s string) { conn.Write([]byte(s + "\r\n")) }
	sc := bufio.NewScanner(conn)
	login := ""
	for sc.Scan() {
		line := sc.Text()
		if rest, ok := strings.CutPrefix(line, "PASS :"); ok {
			login, _, _ = strings.Cut(rest, ":")
		}
		z.mu.Lock()
		z.lines[login] = append(z.lines[login], line)
		z.mu.Unlock()
		switch {
		case strings.HasPrefix(line, "CAP LS"):
			send(":irc.znc.in CAP * LS :batch server-time znc.in/self-message znc.in/playback")
		case strings.HasPrefix(line, "CAP REQ :"):
			send(":irc.znc.in CAP tester ACK :" + strings.TrimPrefix(line, "CAP REQ :"))
		case line == "CAP END":
			send(":irc.znc.in 001 tester :Welcome")
		case line == "PRIVMSG *status :ListNetworks":
			send(":*status!znc@znc.in PRIVMSG tester :| Network | On IRC | IRC Server | IRC User | Channels |")
			send(":*status!znc@znc.in PRIVMSG tester :| libera  | Yes    | irc.libera.chat | tester | 3 |")
		case strings.HasPrefix(line, "PING :"):
			send(":irc.znc.in PONG irc.znc.in " + strings.TrimPrefix(line, "PING :"))
		case line == "PRIVMSG *playback :PLAY * 0":
			send("@time=2026-01-02T10:00:00.000Z :bob!b@h PRIVMSG tester :live")
			send(":irc.znc.in BATCH +p znc.in/playback bob")
			send("@batch=p;time=2026-01-02T10:00:00.000Z :bob!b@h PRIVMSG tester :live")
			send("@batch=p;time=2026-01-02T10:00:01.000Z :tester!t@h PRIVMSG bob :mine, from my phone")
			send(":irc.znc.in BATCH -p")
			send("@time=2026-01-02T10:00:02.000Z :tester!t@h PRIVMSG bob :self-message")
		}
	}
}

func TestZNCLoginDiscoveryAndPlayback(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	z := &zncFake{lines: map[string][]string{}}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go z.serve(conn)
		}
	}()
	m := NewManager()
	p := testProfile(&fakeServer{ln: ln})
	p.Bouncer, p.Channels, p.SASLUser = "znc", nil, "u"
	m.Lock()
	parent := m.Connect(p, "secret", "")
	m.Unlock()
	t.Cleanup(m.Shutdown)
	waitFor(t, m, "replay", func() bool {
		c := m.Network("t1/libera")
		return c != nil && c.Ready && len(c.State.Buffer("bob").Entries) >= 3
	})
	if !z.got("u@irkki-control", "PASS :u@irkki-control:secret") || !z.got("u/libera", "PASS :u/libera:secret") {
		t.Errorf("logins: %v", z.lines)
	}
	if z.got("u@irkki-control", "PRIVMSG *playback :PLAY * 0") {
		t.Error("the control login must not replay")
	}
	m.Lock()
	defer m.Unlock()
	want := "<bob> live|<tester> mine, from my phone|<tester> self-message"
	if got := entries(m.Network("t1/libera"), "bob"); got != want {
		t.Errorf("conversation = %q, want %q", got, want)
	}
	if len(parent.Upstreams()) != 1 || parent.CanManageNetworks() {
		t.Errorf("znc networks are listed, not managed: %+v", parent.Upstreams())
	}
}

func TestHistoryTargetsOpensMissedConversations(t *testing.T) {
	srv := newFakeServer(t, "batch server-time message-tags draft/chathistory")
	srv.mu.Lock()
	srv.onLine = func(s *fakeServer, line string) {
		if strings.HasPrefix(line, "CHATHISTORY TARGETS") {
			s.send(":irc.test CHATHISTORY TARGETS carol 2026-01-02T10:00:00.000Z")
		}
	}
	srv.mu.Unlock()
	m := NewManager()
	p := testProfile(srv)
	p.Channels = nil
	m.Lock()
	m.Connect(p, "", "")
	m.Unlock()
	t.Cleanup(m.Shutdown)
	waitFor(t, m, "history request", func() bool { return srv.received("CHATHISTORY LATEST carol") })
}

func TestReplayedLinesPastTheReadPositionAreUnread(t *testing.T) {
	m := NewManager()
	alerts := 0
	m.OnAlert = func(*Network, string, core.Entry) { alerts++ }
	n := m.Add(core.Profile{ID: "x", Nick: "me", ReadMarkers: map[string]time.Time{"#go": time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)}})
	n.historyBatch(&irc.HistoryBatch{Target: "#go", Kind: "znc.in/playback", Messages: []irc.Message{
		mustParse(t, "@time=2026-01-02T09:00:00.000Z :bob!b@h PRIVMSG #go :seen"),
		mustParse(t, "@time=2026-01-02T11:00:00.000Z :bob!b@h PRIVMSG #go :me: missed"),
		mustParse(t, "@time=2026-01-02T11:01:00.000Z :me!m@h PRIVMSG #go :my own"),
	}})
	b := n.State.Buffer("#go")
	if b.Unread != 1 || b.Highlights != 1 || alerts != 0 {
		t.Errorf("unread=%d highlights=%d alerts=%d", b.Unread, b.Highlights, alerts)
	}
}
