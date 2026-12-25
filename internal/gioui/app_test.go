//go:build cgo && !ci

package gioui

import (
	"bufio"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
)

// fakeServer is just enough of an IRC server to register one client, let it
// join a channel and talk.
type fakeServer struct {
	ln    net.Listener
	mu    sync.Mutex
	lines []string
	conn  net.Conn
}

func newFakeServer(t *testing.T) *fakeServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &fakeServer{ln: ln}
	t.Cleanup(func() { ln.Close() })
	go s.serve()
	return s
}

func (s *fakeServer) send(line string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn != nil {
		s.conn.Write([]byte(line + "\r\n"))
	}
}

func (s *fakeServer) received(prefix string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, l := range s.lines {
		if strings.HasPrefix(l, prefix) {
			return true
		}
	}
	return false
}

func (s *fakeServer) count(prefix string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, l := range s.lines {
		if strings.HasPrefix(l, prefix) {
			n++
		}
	}
	return n
}

func (s *fakeServer) serve() {
	conn, err := s.ln.Accept()
	if err != nil {
		return
	}
	s.mu.Lock()
	s.conn = conn
	s.mu.Unlock()
	sc := bufio.NewScanner(conn)
	for sc.Scan() {
		line := sc.Text()
		s.mu.Lock()
		s.lines = append(s.lines, line)
		s.mu.Unlock()
		switch {
		case strings.HasPrefix(line, "CAP LS"):
			s.send(":irc.test CAP * LS :")
		case strings.HasPrefix(line, "USER"):
			s.send(":irc.test 001 tester :Welcome to the test network")
		case strings.HasPrefix(line, "JOIN "):
			ch := strings.TrimPrefix(line, "JOIN ")
			s.send(":tester!t@h JOIN " + ch)
			s.send(":irc.test 353 tester = " + ch + " :@op tester bob")
			s.send(":irc.test 366 tester " + ch + " :End of /NAMES list.")
		}
	}
}

func waitFor(t *testing.T, a *App, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		a.mgr.Lock()
		ok := cond()
		a.mgr.Unlock()
		if ok {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestConnectJoinChatAndCommands(t *testing.T) {
	srv := newFakeServer(t)
	a, err := newApp()
	if err != nil {
		t.Fatal(err)
	}
	p := core.Profile{ID: "t1", Name: "Test", Address: srv.ln.Addr().String(), Nick: "tester", DisableTLS: true, Channels: []string{"#go"}}
	a.mgr.Lock()
	a.connectProfile(p, "")
	n := a.networks()[0]
	a.mgr.Unlock()
	t.Cleanup(func() { a.mgr.Lock(); a.disconnect(n); a.mgr.Unlock() })

	waitFor(t, a, "registration", func() bool { return n.Ready })
	waitFor(t, a, "autojoin", func() bool { return len(n.State.Roster.Members("#go")) == 3 })

	// The server speaks in the channel: it must land in the buffer, unread,
	// with a mention flag, and show in the Mentions view.
	a.mgr.Lock()
	a.selectBuffer(n, "Server")
	a.mgr.Unlock()
	srv.send(":bob!b@h PRIVMSG #go :tester: hello there")
	waitFor(t, a, "message", func() bool {
		for _, e := range n.State.Buffer("#go").Entries {
			if strings.Contains(e.Text, "hello there") {
				return true
			}
		}
		return false
	})
	a.mgr.Lock()
	b := n.State.Buffer("#go")
	if b.Highlights != 1 || len(a.collectMentions()) != 1 {
		t.Errorf("mention not tracked: highlights=%d mentions=%d", b.Highlights, len(a.collectMentions()))
	}
	// Ctrl+G / Ctrl+Y go to it, and reading it clears the badge.
	a.nextUnread(true)
	if a.sel.name != "#go" || b.Unread != 0 || !n.view("#go").hasDivider {
		t.Errorf("nextUnread: sel=%q unread=%d divider=%v", a.sel.name, b.Unread, n.view("#go").hasDivider)
	}
	// Typed chat goes to the server and is echoed locally (no echo-message here).
	a.submit("hi bob")
	a.submit("/me waves")
	a.mgr.Unlock()
	waitFor(t, a, "own lines", func() bool {
		var hi, waves bool
		for _, e := range b.Entries {
			hi = hi || strings.Contains(e.Text, "<tester> hi bob")
			waves = waves || strings.Contains(e.Text, "* tester waves")
		}
		return hi && waves
	})
	waitFor(t, a, "server got chat", func() bool {
		return srv.received("PRIVMSG #go :hi bob") && srv.received("PRIVMSG #go :\x01ACTION waves")
	})
	a.mgr.Lock()
	var texts []string
	for _, e := range b.Entries {
		texts = append(texts, e.Text)
	}
	a.mgr.Unlock()
	if joined := strings.Join(texts, "|"); !strings.Contains(joined, "<tester> hi bob") || !strings.Contains(joined, "* tester waves") {
		t.Errorf("local echo missing: %q", joined)
	}

	// Slash commands go through the shared registry.
	a.mgr.Lock()
	a.submit("/join #extra")
	a.submit("/help")
	a.submit("/nosuch")
	a.submit("/list-buffers-not-real")
	a.mgr.Unlock()
	waitFor(t, a, "JOIN sent", func() bool { return srv.received("JOIN #extra") })
	waitFor(t, a, "join focus", func() bool { return a.sel.name == "#extra" })
	a.mgr.Lock()
	defer a.mgr.Unlock()
	var all []string
	for _, e := range n.State.Buffer("#go").Entries {
		all = append(all, e.Text)
	}
	if text := strings.Join(all, "\n"); !strings.Contains(text, "/join") || !strings.Contains(text, "Unknown command /nosuch") {
		t.Errorf("/help or unknown-command output missing:\n%s", text)
	}
}

func TestHistoryAndSwitching(t *testing.T) {
	a, err := newApp()
	if err != nil {
		t.Fatal(err)
	}
	a.loadDemo()
	a.mgr.Lock()
	defer a.mgr.Unlock()
	refs := a.allBuffers()
	if len(refs) < 5 || refs[0].name != "Server" {
		t.Fatalf("buffers: %+v", refs)
	}
	a.selectBuffer(refs[0].net, refs[0].name)
	a.step(1)
	if a.sel.name != refs[1].name {
		t.Errorf("step forward: %q", a.sel.name)
	}
	a.step(-1)
	a.step(-1)
	if a.sel.net != refs[len(refs)-1].net || a.sel.name != refs[len(refs)-1].name {
		t.Errorf("step wraps to last: %q", a.sel.name)
	}
	// Per-buffer input history.
	a.selectBuffer(refs[0].net, "#irkki")
	a.submit("first")
	a.submit("second")
	a.historyStep(-1)
	if a.input.Text() != "second" {
		t.Errorf("history up: %q", a.input.Text())
	}
	a.historyStep(-1)
	a.historyStep(1)
	a.historyStep(1)
	if a.input.Text() != "" {
		t.Errorf("history down restores the draft: %q", a.input.Text())
	}
	// Closing a channel hides it and falls back to Server.
	a.closeBuffer()
	if a.sel.name != "Server" {
		t.Errorf("close: %q", a.sel.name)
	}
	for _, name := range refs[0].net.Buffers() {
		if name == "#irkki" {
			t.Error("closed buffer still listed")
		}
	}
}
