package session

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
)

const ircv3 = "message-tags server-time batch draft/chathistory draft/read-marker echo-message"

func connect(t *testing.T, srv *fakeServer, tweak func(*Manager)) (*Manager, *Network) {
	t.Helper()
	m := NewManager()
	if tweak != nil {
		tweak(m)
	}
	m.Lock()
	n := m.Connect(testProfile(srv), "", "")
	m.Unlock()
	t.Cleanup(func() { m.Shutdown() })
	waitFor(t, m, "registration", func() bool { return n.Ready })
	waitFor(t, m, "autojoin", func() bool { return len(n.State.Roster.Members("#go")) == 3 })
	return m, n
}

func TestChatHistoryOnJoinAndScrollBack(t *testing.T) {
	srv := newFakeServer(t, ircv3)
	srv.mu.Lock()
	srv.onLine = func(s *fakeServer, line string) {
		if strings.HasPrefix(line, "CHATHISTORY LATEST #go") {
			s.send(":irc.test BATCH +b1 chathistory #go")
			s.send("@batch=b1;time=2024-01-01T09:00:00.000Z;msgid=m1 :bob!b@h PRIVMSG #go :first")
			s.send("@batch=b1;time=2024-01-01T10:00:00.000Z;msgid=m2 :bob!b@h PRIVMSG #go :second")
			s.send(":irc.test BATCH -b1")
		}
		if strings.HasPrefix(line, "CHATHISTORY BEFORE #go") {
			s.send(":irc.test BATCH +b2 chathistory #go")
			s.send("@batch=b2;time=2024-01-01T08:00:00.000Z;msgid=m0 :bob!b@h PRIVMSG #go :zeroth")
			s.send(":irc.test BATCH -b2")
		}
	}
	srv.mu.Unlock()
	m, n := connect(t, srv, nil)
	waitFor(t, m, "latest history", func() bool { return strings.Contains(entries(n, "#go"), "second") })
	if got := entries(n, "#go"); !strings.Contains(got, "<bob> first|<bob> second") {
		t.Fatalf("history order: %q", got)
	}
	for _, e := range n.State.Buffer("#go").Entries {
		if e.Unread && e.Kind == core.EventNone {
			t.Errorf("replayed history must not be unread: %+v", e)
		}
	}
	m.Lock()
	n.TakeShift("#go") // what a frontend does when it has repositioned the view
	n.RequestHistory("#go", true)
	m.Unlock()
	waitFor(t, m, "older history", func() bool { return strings.Contains(entries(n, "#go"), "zeroth") })
	m.Lock()
	defer m.Unlock()
	if got := n.TakeShift("#go"); got != 1 {
		t.Errorf("scroll shift = %d, want the 1 older line", got)
	}
	if n.TakeShift("#go") != 0 {
		t.Error("shift is not cleared after it is taken")
	}
}

func TestFocusAwareUnreadAndReadMarkers(t *testing.T) {
	srv := newFakeServer(t, ircv3)
	m, n := connect(t, srv, nil)
	stamp := func(d time.Duration) string { return time.Now().Add(d).UTC().Format("2006-01-02T15:04:05.000Z") }
	first, second := stamp(time.Hour), stamp(2*time.Hour)
	m.Lock()
	n.MarkRead("#go")
	m.SetViewing(n, "#go")
	m.SetFocused(false)
	m.Unlock()

	srv.send("@time=" + first + " :bob!b@h PRIVMSG #go :hello unfocused")
	waitFor(t, m, "line", func() bool { return strings.Contains(entries(n, "#go"), "unfocused") })
	m.Lock()
	if b := n.State.Buffer("#go"); b.Unread != 1 {
		t.Errorf("a line in the viewed buffer of an unfocused window must stay unread, got %d", b.Unread)
	}
	m.SetFocused(true) // regaining focus reads what is on screen
	if b := n.State.Buffer("#go"); b.Unread != 0 {
		t.Errorf("focus did not mark the viewed buffer read: %d", b.Unread)
	}
	m.Unlock()
	waitFor(t, m, "read marker sent", func() bool { return srv.received("MARKREAD #go timestamp=" + first) })

	// A marker from another client of ours moves the position here too.
	srv.send("@time=" + second + " :bob!b@h PRIVMSG #go :another")
	waitFor(t, m, "second line", func() bool { return strings.Contains(entries(n, "#go"), "another") })
	m.Lock()
	m.SetFocused(false)
	m.Unlock()
	srv.send("@time=" + stamp(3*time.Hour) + " :bob!b@h PRIVMSG #go :third")
	waitFor(t, m, "third", func() bool { return strings.Contains(entries(n, "#go"), "third") })
	srv.send(":irc.test MARKREAD #go timestamp=" + stamp(3*time.Hour))
	waitFor(t, m, "remote marker", func() bool { return n.State.Buffer("#go").Unread == 0 })
}

func TestIgnoreRulesDropChat(t *testing.T) {
	srv := newFakeServer(t, "")
	m, n := connect(t, srv, func(m *Manager) { m.Prefs.IgnoreRules = []string{"bob!*@*"} })
	srv.send(":bob!b@h PRIVMSG #go :you should not see this")
	srv.send(":carol!c@h PRIVMSG #go :but this")
	waitFor(t, m, "carol", func() bool { return strings.Contains(entries(n, "#go"), "but this") })
	if strings.Contains(entries(n, "#go"), "should not") {
		t.Errorf("ignored line shown: %q", entries(n, "#go"))
	}
}

func TestTypingIndicatorAndSending(t *testing.T) {
	srv := newFakeServer(t, ircv3)
	m, n := connect(t, srv, func(m *Manager) { m.Prefs.SendTyping = true })
	srv.send("@+typing=active :bob!b@h TAGMSG #go")
	waitFor(t, m, "typing", func() bool { return n.TypingLine("#go", time.Now()) != "" })
	srv.send(":bob!b@h PRIVMSG #go :done typing")
	waitFor(t, m, "typing cleared by message", func() bool { return n.TypingLine("#go", time.Now()) == "" })
	if strings.Contains(entries(n, "#go"), "TAGMSG") {
		t.Error("typing notification became a chat line")
	}
	m.Lock()
	n.TypingInput("#go", "hello")
	m.Unlock()
	waitFor(t, m, "own typing sent", func() bool { return srv.received("@+typing=active TAGMSG #go") })
}

func TestMuteHideAndPersistedFlags(t *testing.T) {
	srv := newFakeServer(t, "")
	var alerts []string
	m, n := connect(t, srv, func(m *Manager) {
		m.OnAlert = func(_ *Network, buffer string, e core.Entry) { alerts = append(alerts, buffer+":"+e.Text) }
	})
	m.Lock()
	n.SetFlag("#go", core.FlagMute, true)
	m.Unlock()
	srv.send(":bob!b@h PRIVMSG #go :tester: ping while muted")
	waitFor(t, m, "line", func() bool { return strings.Contains(entries(n, "#go"), "muted") })
	m.Lock()
	defer m.Unlock()
	if len(alerts) != 0 || !n.Muted("#go") {
		t.Errorf("muted buffer alerted: %v muted=%v", alerts, n.Muted("#go"))
	}
	n.SetHidden("#go", true)
	for _, name := range n.Buffers() {
		if name == "#go" {
			t.Error("hidden buffer is listed")
		}
	}
	if !n.IsHidden("#go") {
		t.Error("hidden flag lost")
	}
	_ = irc.Message{}
}

type fakeHooks struct {
	mu     sync.Mutex
	events []string
}

func (h *fakeHooks) FilterIRC(netID, network string, m irc.Message) (irc.Message, bool) {
	if m.Command != "PRIVMSG" || len(m.Params) < 2 {
		return m, false
	}
	switch {
	case strings.Contains(m.Params[1], "spam"):
		return m, true
	case strings.Contains(m.Params[1], "foo"):
		m.Params = []string{m.Params[0], strings.ReplaceAll(m.Params[1], "foo", "bar")}
	}
	return m, false
}

func (h *fakeHooks) FilterRelay(buffer RelayBuffer, r relay.Response) (relay.Response, bool) {
	if r.Event != "buffer_line_added" {
		return r, false
	}
	if _, name, ok := buffer(r.BufferID); !ok || name == "" {
		return r, false
	}
	var line relay.Line
	if json.Unmarshal(r.Body, &line) == nil && strings.Contains(line.Message, "spam") {
		return r, true
	}
	return r, false
}

func (h *fakeHooks) Emit(event string, fields map[string]any) {
	h.mu.Lock()
	h.events = append(h.events, event+":"+fields["network"].(string))
	h.mu.Unlock()
}

func TestScriptHooksFilterLinesAndSeeConnectionEvents(t *testing.T) {
	srv := newFakeServer(t, "")
	h := &fakeHooks{}
	m, n := connect(t, srv, func(m *Manager) { m.Hooks = h })
	srv.send(":bob!b@h PRIVMSG #go :buy spam now")
	srv.send(":bob!b@h PRIVMSG #go :a foo line")
	srv.send(":bob!b@h PRIVMSG #go :done")
	waitFor(t, m, "last line", func() bool { return strings.Contains(entries(n, "#go"), "done") })
	got := entries(n, "#go")
	if strings.Contains(got, "spam") || strings.Contains(got, "foo") || !strings.Contains(got, "<bob> a bar line") {
		t.Errorf("filter ignored: %q", got)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.events) == 0 || !strings.HasPrefix(h.events[0], "connect:") {
		t.Errorf("events: %v", h.events)
	}
}
