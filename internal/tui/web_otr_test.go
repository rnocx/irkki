//go:build libotr && cgo && !noweb

package tui

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/relayapi"
	"github.com/rnocx/irkki/internal/webbridge"
)

// otrServer is just enough IRC for two clients to talk to each other.
type otrServer struct {
	mu    sync.Mutex
	conns map[string]net.Conn
	seen  []string
}

func (s *otrServer) serve(c net.Conn) {
	defer c.Close()
	nick := ""
	scan := bufio.NewScanner(c)
	for scan.Scan() {
		line := scan.Text()
		s.mu.Lock()
		s.seen = append(s.seen, line)
		switch verb, rest, _ := strings.Cut(line, " "); verb {
		case "CAP":
			if strings.HasPrefix(rest, "LS") {
				fmt.Fprint(c, ":s CAP * LS :\r\n")
			}
		case "NICK":
			nick = rest
			s.conns[nick] = c
		case "USER":
			fmt.Fprintf(c, ":s 001 %s :Welcome\r\n", nick)
		case "JOIN":
			fmt.Fprintf(c, ":%s!u@h JOIN %s\r\n:s 353 %s = %s :me ann\r\n:s 366 %s %s :end\r\n", nick, rest, nick, rest, nick, rest)
		case "PRIVMSG":
			target, _, _ := strings.Cut(rest, " ")
			if peer := s.conns[target]; peer != nil {
				fmt.Fprintf(peer, ":%s!u@h %s\r\n", nick, line)
			}
		}
		s.mu.Unlock()
	}
}

func (s *otrServer) sent(text string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.ContainsFunc(s.seen, func(line string) bool { return strings.Contains(line, text) })
}

func TestRelayOTR(t *testing.T) {
	dir := t.TempDir()
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(key, dir)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	server := &otrServer{conns: map[string]net.Conn{}}
	go func() {
		for {
			c, err := listener.Accept()
			if err != nil {
				return
			}
			go server.serve(c)
		}
	}()
	start := func(nick string) (*app, *network) {
		a := newApp()
		runSim(t, a)
		a.ui.QueueUpdateDraw(func() {
			a.connect(core.Profile{ID: "otr-" + nick, Name: "Local", Address: listener.Addr().String(), Nick: nick, DisableTLS: true, Channels: []string{"#go"}}, "", "")
		})
		var n *network
		waitSim(t, a, func() bool { n = a.networks[0]; return n.status == "connected" })
		return a, n
	}
	host, hn := start("me")
	peer, pn := start("ann")
	var native, browser, plain *webView
	host.ui.QueueUpdateDraw(func() {
		host.nativeView = host.newWebView()
		native = host.nativeView
		native.otr, native.chats = true, true
		host.startWebView()
		browser = host.web
		hn.state.Buffer("ann").Append("<ann> before sharing")
		host.render()
	})
	row := func(v *webView) (found webbridge.Buffer, id uint64) {
		host.ui.QueueUpdate(func() {
			for _, n := range v.previous {
				for _, b := range n.Buffers {
					if b.Private {
						found, id = b, n.ID
					}
				}
			}
		})
		return found, id
	}
	control := func(a *app, n *network, to, operation, argument string) []string {
		var notices []string
		lines, err := n.irc.OTRControl(to, operation, argument)
		if err != nil {
			t.Log(operation, err)
		}
		return append(notices, lines...)
	}
	eventually := func(what string, ok func() bool) {
		t.Helper()
		for deadline := time.Now().Add(30 * time.Second); !ok(); time.Sleep(50 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatal("timed out:", what)
			}
		}
	}
	// The peer starts, and the host accepts on its own.
	control(peer, pn, "me", "start", "")
	var shared webbridge.Buffer
	var netID uint64
	eventually("conversation shared", func() bool {
		host.ui.QueueUpdateDraw(host.render)
		shared, netID = row(native)
		var lock otr.Lock
		host.ui.QueueUpdate(func() { lock, _ = hn.irc.OTRSession("ann") })
		return shared.Target != 0 && lock == otr.LockUnverified
	})
	if !slices.ContainsFunc(shared.Lines, func(l webbridge.Line) bool { return strings.Contains(l.Text, "before sharing") }) {
		t.Fatal("history missing")
	}
	if b, _ := row(browser); b.ID != 0 {
		t.Fatal("browser saw an OTR conversation")
	}
	send := func(b webbridge.Buffer, text string) error {
		return native.Send(t.Context(), webbridge.Send{Network: netID, Buffer: b.ID, Target: b.Target, Text: text})
	}
	if send(shared, "too early") == nil || server.sent("too early") {
		t.Fatal("sent before verification")
	}
	cfg := relayapi.Config{Address: "127.0.0.1:0", Queries: true, Verify: func(password string) bool { return password == "relay test password" }}
	cfg.OTR = true
	relayServer, err := relayapi.Start(cfg, native)
	if err != nil {
		t.Fatal(err)
	}
	defer relayServer.Stop()
	guest := newApp()
	runSim(t, guest)
	guest.ui.QueueUpdateDraw(func() {
		guest.connect(core.Profile{ID: "remote:home", Backend: "irkki", Name: "home", Address: relayServer.URL}, "relay test password", "")
	})
	var remote *network
	var name string
	waitSim(t, guest, func() bool {
		for _, n := range guest.networks {
			for key := range n.remote {
				if n.profile.Backend == "irkki" && n.metadata[key].Local["type"] == "private" {
					remote, name = n, key
					return true
				}
			}
		}
		return false
	})
	command := func(text string) {
		guest.ui.QueueUpdateDraw(func() {
			guest.selectBuffer(selection{remote, name})
			guest.input.SetText(text)
			guest.input.done(tcell.KeyEnter)
		})
	}
	// find returns the guest's first line containing text.
	find := func(text string) (entry core.Entry, found bool) {
		guest.ui.QueueUpdate(func() {
			for _, e := range remote.state.Buffer(name).Entries {
				if strings.Contains(e.Text, text) {
					entry, found = e, true
					return
				}
			}
		})
		return entry, found
	}
	lockOf := func() (lock otr.Lock) {
		host.ui.QueueUpdate(func() { lock, _ = hn.irc.OTRSession("ann") })
		return lock
	}
	command("/otr status")
	fingerprint := ""
	eventually("fingerprint on the guest", func() bool {
		e, _ := find("peer fingerprint: ")
		_, fingerprint, _ = strings.Cut(e.Text, "peer fingerprint: ")
		return fingerprint != ""
	})
	command("/otr verify " + strings.Repeat("0", 40))
	command("/otr trust")
	time.Sleep(time.Second)
	if lockOf() != otr.LockUnverified {
		t.Fatal("trust changed without the right fingerprint")
	}
	command("/otr verify " + fingerprint)
	eventually("verified", func() bool { return lockOf() == otr.LockVerified })
	eventually("send accepted", func() bool {
		if _, sent := find("over the relay"); sent {
			return true
		}
		command("over the relay")
		time.Sleep(500 * time.Millisecond)
		return false
	})
	eventually("padlock on the guest", func() bool {
		e, _ := find("over the relay")
		return e.Lock == otr.LockVerified
	})
	eventually("peer decrypted", func() bool {
		found := false
		peer.ui.QueueUpdate(func() {
			found = slices.ContainsFunc(pn.state.Buffer("me").Entries, func(e core.Entry) bool { return strings.Contains(e.Text, "over the relay") })
		})
		return found
	})
	if server.sent("over the relay") {
		t.Fatal("plaintext on the wire")
	}
	// History the host loads later reaches the guest too.
	host.ui.QueueUpdateDraw(func() {
		old := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano)
		hn.state.PlaybackMessage(irc.Message{Prefix: "ann!u@h", Command: "PRIVMSG", Params: []string{"me", "older history"}, Tags: map[string]string{"time": old}}, false)
		host.render()
		if !slices.ContainsFunc(hn.state.Buffer("ann").Entries, func(e core.Entry) bool { return strings.Contains(e.Text, "older history") }) {
			t.Error("history fixture was not inserted")
		}
	})
	verified, _ := row(native)
	// Guests get it, marked so that it doesn't alert them.
	if !slices.ContainsFunc(verified.Lines, func(l webbridge.Line) bool { return strings.Contains(l.Text, "older history") && l.Playback }) {
		t.Fatal("loaded history missing", verified.Lines)
	}
	channel := func() (found webbridge.Buffer) {
		host.ui.QueueUpdate(func() {
			for _, n := range native.previous {
				for _, b := range n.Buffers {
					if b.Name == "#go" {
						found = b
					}
				}
			}
		})
		return found
	}
	private := func(text string) error {
		b := channel()
		return native.Send(t.Context(), webbridge.Send{Network: netID, Buffer: b.ID, Target: b.Target, Peer: "ann", Text: text})
	}
	// A target from before the host turned OTR off must not send in the clear.
	control(host, hn, "ann", "off", "")
	if err := send(verified, "typed while encrypted"); !errors.Is(err, webbridge.ErrTarget) || server.sent("typed while encrypted") {
		t.Fatal("stale target accepted", err)
	}
	if err := private("msg after off"); !errors.Is(err, webbridge.ErrTarget) || server.sent("msg after off") {
		t.Fatal("/msg reached an OTR contact", err)
	}
	host.ui.QueueUpdateDraw(func() {
		plain = host.newWebView()
		host.nativeView = plain
		host.render()
	})
	if b, _ := row(plain); b.ID != 0 {
		t.Fatal("shared without -otr")
	}
}
