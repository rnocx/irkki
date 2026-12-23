package tui

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/injected"
	"github.com/rnocx/irkki/internal/relay"
)

type dialogRelay struct {
	relay.Session
	injected.NetworkManager
}

func (dialogRelay) ListNetworks(context.Context) ([]injected.Network, error) {
	return []injected.Network{{ID: "1", Name: "Ergo", Host: "irc.ergo.chat", Port: 6697, Nickname: "me"}}, nil
}
func (dialogRelay) Close() error { return nil }

func TestInjectedNetworksScreen(t *testing.T) {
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
	n := &network{profile: core.Profile{ID: "i", Name: "Injected", Backend: "injected-api"}, state: core.NewState("me"), relay: dialogRelay{}, ids: map[relay.ID]string{}}
	a.ui.QueueUpdateDraw(func() {
		a.networks = append(a.networks, n)
		a.selected = selection{n, "Server"}
		a.injectedNetworksDialog(n)
		// What the session says about its networks is for the desktop
		// client; the terminal takes it in its stride.
		for _, kind := range []string{"network-state", "network-removed", "networks-changed", "networks-listed"} {
			a.relayEvent(n, relay.Response{Code: 200, Type: kind, Body: json.RawMessage(`{}`)})
		}
	})
	listed := false
	for deadline := time.Now().Add(3 * time.Second); !listed && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		a.ui.QueueUpdateDraw(func() {
			if list, ok := a.ui.GetFocus().(*tview.List); ok && list.GetItemCount() == 1 {
				main, secondary := list.GetItemText(0)
				listed = main == "Ergo" && strings.Contains(secondary, "irc.ergo.chat:6697")
			}
		})
	}
	if !listed {
		t.Error("networks not listed")
	}
	a.ui.QueueUpdate(func() { a.shutdown() })
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("terminal failed to stop")
	}
}
