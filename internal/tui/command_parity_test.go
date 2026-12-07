package tui

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/command"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/gdamore/tcell/v2"
)

// Every command registered for the TUI must be handled somewhere in send().
// A command that falls through to the plain-IRC default branch reports
// "is not available on Direct IRC", which is what this test detects. Skipped: /quit ends
// the app; /topic and /part reach the stub client; /close, /disconnect and
// /reconnect tear the stub client down (each has its own exact-match handler
// and workflow tests).
func TestEveryRegisteredTUICommandIsRecognized(t *testing.T) {
	a := newApp()
	defer a.cancel()
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	screen.SetSize(110, 32)
	a.ui.SetScreen(screen)
	ready := make(chan struct{})
	var once sync.Once
	a.ui.SetBeforeDrawFunc(func(tcell.Screen) bool { once.Do(func() { close(ready) }); return false })
	go a.ui.Run()
	defer a.ui.Stop()
	select {
	case <-ready:
	case <-time.After(3 * time.Second):
		t.Fatal("terminal did not start")
	}
	skip := map[string]bool{"/quit": true, "/topic": true, "/part": true, "/close": true, "/disconnect": true, "/reconnect": true}
	// Commands that only match with arguments.
	sample := map[string]string{"/width": " buffers 20"}
	for _, spec := range command.For(true) {
		if skip[spec.Name] {
			continue
		}
		name := spec.Name
		a.ui.QueueUpdateDraw(func() {
			n := &network{profile: core.Profile{ID: "n", Name: "Network"}, state: core.NewState("me"), closed: map[string]bool{}, irc: &irc.Client{}}
			a.networks = []*network{n}
			a.selected = selection{n, "Server"}
			a.message("SENTINEL")
			a.send(name + sample[name])
		})
		time.Sleep(60 * time.Millisecond)
		a.ui.QueueUpdateDraw(func() {
			if got := a.status.GetText(true); strings.Contains(got, "is not available on Direct IRC") {
				t.Errorf("%s is registered for the TUI but not handled: %q", name, got)
			}
			if a.pages.HasPage("dialog") {
				a.dismiss()
			}
		})
	}
}

// Proves the detector works: a GUI-only command must be reported unsupported.
func TestTUIParityDetectorSeesUnhandledCommand(t *testing.T) {
	a := newApp()
	defer a.cancel()
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	screen.SetSize(110, 32)
	a.ui.SetScreen(screen)
	ready := make(chan struct{})
	var once sync.Once
	a.ui.SetBeforeDrawFunc(func(tcell.Screen) bool { once.Do(func() { close(ready) }); return false })
	go a.ui.Run()
	defer a.ui.Stop()
	<-ready
	a.ui.QueueUpdateDraw(func() {
		n := &network{profile: core.Profile{ID: "n", Name: "Network"}, state: core.NewState("me"), closed: map[string]bool{}, irc: &irc.Client{}}
		a.networks = []*network{n}
		a.selected = selection{n, "Server"}
		a.send("/clear")
	})
	waitSim(t, a, func() bool { return strings.Contains(a.status.GetText(true), "/clear is not available on Direct IRC") })
}
