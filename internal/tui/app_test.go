package tui

import (
	"github.com/rnocx/irkki/internal/core"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestTerminalNavigationAndPasteGuard(t *testing.T) {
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
	done := make(chan error, 1)
	go func() { done <- a.ui.Run() }()
	select {
	case <-ready:
	case <-time.After(3 * time.Second):
		t.Fatal("terminal did not start")
	}
	a.ui.QueueUpdateDraw(func() {
		n := &network{profile: core.Profile{Name: "Test"}, state: core.NewState("me")}
		n.state.Buffer("#go").Append("hello")
		a.networks = append(a.networks, n)
		a.selected = selection{n, "#go"}
		a.render()
		if !strings.Contains(a.chat.GetText(false), "hello") {
			t.Error("transcript missing")
		}
		a.input.PasteHandler()("/quit\n", func(p tview.Primitive) {})
	})
	// Test capture without letting multiline paste become a command.
	a.ui.QueueUpdateDraw(func() {
		if a.input.GetText() != "" {
			t.Error("multiline paste accepted")
		}
		a.connectionDialog()
		if !a.pages.HasPage("dialog") {
			t.Error("connection dialog missing")
		}
		a.dismiss()
		a.showBuffers = false
		a.showNicks = false
		a.relayout()
		a.shutdown()
	})
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("terminal failed to stop")
	}
}
