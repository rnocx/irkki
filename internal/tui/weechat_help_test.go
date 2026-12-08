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
