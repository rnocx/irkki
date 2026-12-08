package tui

import (
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/gdamore/tcell/v2"
	"testing"
	"time"
)

type scrollingSession struct {
	relay.Session
	entered chan struct{}
	release chan struct{}
	deliver func()
}

func (s *scrollingSession) Input(relay.ID, string) error {
	close(s.entered)
	<-s.release
	s.deliver()
	return nil
}
func (s *scrollingSession) Read(relay.ID) error { return nil }
func (s *scrollingSession) Close() error        { return nil }

func TestInjectedSendResumesTailInTerminal(t *testing.T) {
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
	destination := selection{n, "injected.net.#go"}
	session := &scrollingSession{entered: make(chan struct{}), release: make(chan struct{})}
	session.deliver = func() {
		a.post(func() {
			n.state.Buffer(destination.name).Add(core.Entry{Text: "<me> just sent", At: time.Now()})
			a.render()
		})
	}
	a.ui.QueueUpdateDraw(func() {
		n.profile.Backend = "injected-api"
		n.generation = 3
		n.status = "connected"
		n.relay = session
		n.remote = map[string]relay.ID{destination.name: 7}
		b := n.state.Buffer(destination.name)
		for i := 0; i < 80; i++ {
			b.Add(core.Entry{Text: "older message", At: time.Now().Add(-time.Minute)})
		}
		a.selected = destination
		a.view(destination).Hold = true
		a.render()
		a.send("just sent")
	})
	select {
	case <-session.entered:
	case <-time.After(time.Second):
		t.Fatal("send missing")
	}
	close(session.release)
	followed := false
	for until := time.Now().Add(2 * time.Second); time.Now().Before(until); {
		a.ui.QueueUpdateDraw(func() { row, _ := a.chat.GetScrollOffset(); followed = !a.view(destination).Hold && row > 0 })
		if followed {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !followed {
		t.Fatal("successful Injected send stayed scrolled up")
	}
}

func TestLateSendDoesNotScrollAnotherBuffer(t *testing.T) {
	a, n := workflowFixture(t)
	destination := selection{n, "#sent"}
	n.state.Buffer(destination.name)
	a.selected = selection{n, "#current"}
	n.state.Buffer(a.selected.name)
	a.view(a.selected).Hold = true
	a.sentTo(destination, n.generation)
	if !a.view(a.selected).Hold || a.selected.name != "#current" {
		t.Fatal("late send moved another buffer")
	}
	a.selected = destination
	a.view(destination).Hold = true
	a.sentTo(destination, n.generation-1)
	if !a.view(destination).Hold {
		t.Fatal("stale session scrolled current buffer")
	}
}
