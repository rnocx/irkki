package tui

import (
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rnocx/irkki/internal/relay"
)

type helpSession struct {
	relay.Session
	sent chan string
}

func (s *helpSession) Input(_ relay.ID, text string) error { s.sent <- text; return nil }
func (s *helpSession) Read(relay.ID) error                 { return nil }
func (s *helpSession) Close() error                        { return nil }

// WeeChat answers /help itself; "/help irkki" is how to reach Irkki's list.
func TestWeeChatHelpIsSentToWeeChat(t *testing.T) {
	a, n := workflowFixture(t)
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	screen.SetSize(100, 30)
	a.ui.SetScreen(screen)
	ready := make(chan struct{}, 1)
	a.ui.SetBeforeDrawFunc(func(tcell.Screen) bool {
		select {
		case ready <- struct{}{}:
		default:
		}
		return false
	})
	done := make(chan error, 1)
	go func() { done <- a.ui.Run() }()
	<-ready
	defer func() { a.ui.QueueUpdateDraw(a.shutdown); <-done }()
	session := &helpSession{sent: make(chan string, 4)}
	target := selection{n, "irc.net.#go"}
	a.ui.QueueUpdateDraw(func() {
		n.profile.Backend = "weechat"
		n.generation = 1
		n.status = "connected"
		n.relay = session
		n.remote = map[string]relay.ID{target.name: 7}
		a.selected = target
		a.dispatch("/help otr")
		a.dispatch("/help irkki join")
	})
	select {
	case got := <-session.sent:
		if got != "/help otr" {
			t.Fatalf("WeeChat got %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("/help was not sent to WeeChat")
	}
	select {
	case got := <-session.sent:
		t.Fatalf("/help irkki must stay local, WeeChat got %q", got)
	case <-time.After(200 * time.Millisecond):
	}
}

func TestWeeChatExplicitRoutesAndLocalClose(t *testing.T) {
	a, n := workflowFixture(t)
	s := &helpSession{sent: make(chan string, 8)}
	n.profile.Backend = "weechat"
	n.status, n.relay = "connected", s
	n.remote = map[string]relay.ID{"irc.net.#go": 7, "irc.server.net": 3}
	n.metadata = map[string]relay.Buffer{
		"irc.net.#go":    {ID: 7, Local: map[string]string{"server": "net", "channel": "#go"}},
		"irc.server.net": {ID: 3, Local: map[string]string{"server": "net", "type": "server"}},
	}
	a.selected = selection{n, "irc.net.#go"}
	n.state.Buffer(a.selected.name)
	runSim(t, a)
	a.ui.QueueUpdateDraw(func() {
		a.dispatch("/irkki version")
		a.dispatch("/irkki bogus")
		a.dispatch("/wc buffer list")
		a.dispatch("/close")
	})
	select {
	case got := <-s.sent:
		if got != "/buffer list" {
			t.Fatal(got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("missing explicit command")
	}
	a.ui.QueueUpdateDraw(func() {
		if a.selected.name != "irc.server.net" || !n.closed.Has(n.state.Roster, "irc.net.#go") {
			t.Error("wrong local close")
		}
	})
	select {
	case got := <-s.sent:
		t.Fatalf("unexpected command %s", got)
	case <-time.After(100 * time.Millisecond):
	}
}
