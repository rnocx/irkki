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

// keyedRelay records what the screen asks Injected to change.
type keyedRelay struct {
	dialogRelay
	mu    *sync.Mutex
	calls *[]string
	saved chan injected.Network
}

func (r keyedRelay) log(call string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	*r.calls = append(*r.calls, call)
}
func (r keyedRelay) ListNetworks(ctx context.Context) ([]injected.Network, error) {
	r.log("list")
	return r.dialogRelay.ListNetworks(ctx)
}
func (r keyedRelay) DeleteNetwork(_ context.Context, id string) error {
	r.log("delete " + id)
	return nil
}
func (r keyedRelay) SaveNetwork(_ context.Context, n injected.Network) error {
	if r.saved != nil {
		r.saved <- n
	}
	r.log("save " + n.ID)
	return nil
}

func TestInjectedDeleteConfirmsAndSaveRefreshes(t *testing.T) {
	a := newApp()
	defer a.cancel()
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	screen.SetSize(110, 40)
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
	defer func() {
		a.ui.QueueUpdate(func() { a.shutdown() })
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("terminal failed to stop")
		}
	}()
	var mu sync.Mutex
	var calls []string
	count := func(call string) int {
		mu.Lock()
		defer mu.Unlock()
		n := 0
		for _, c := range calls {
			if c == call {
				n++
			}
		}
		return n
	}
	wait := func(what string, ok func() bool) {
		t.Helper()
		for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			got := false
			a.ui.QueueUpdateDraw(func() { got = ok() })
			if got {
				return
			}
			if time.Now().After(deadline) {
				t.Fatal("timed out waiting for " + what)
			}
		}
	}
	listed := func() bool {
		list, ok := a.ui.GetFocus().(*tview.List)
		if !ok || list.GetItemCount() != 1 {
			return false
		}
		main, _ := list.GetItemText(0)
		return main == "Ergo"
	}
	key := func(k tcell.Key, r rune) { a.ui.QueueEvent(tcell.NewEventKey(k, r, tcell.ModNone)) }
	press := func(r rune) { key(tcell.KeyRune, r) }
	confirming := func() bool { _, ok := a.ui.GetFocus().(*tview.Button); return ok }

	saved := make(chan injected.Network, 1)
	n := &network{profile: core.Profile{ID: "i", Name: "Injected", Backend: "injected-api"}, state: core.NewState("me"), relay: keyedRelay{mu: &mu, calls: &calls, saved: saved}, ids: map[relay.ID]string{}}
	a.ui.QueueUpdateDraw(func() {
		a.networks = append(a.networks, n)
		a.selected = selection{n, "Server"}
		a.injectedNetworksDialog(n)
	})
	wait("the list", listed)

	// n, Esc and Enter (Cancel has the focus) keep the network.
	for _, cancel := range []func(){func() { press('n') }, func() { key(tcell.KeyEscape, 0) }, func() { key(tcell.KeyEnter, 0) }} {
		press('d')
		wait("the question", confirming)
		cancel()
		wait("the list again", listed)
	}
	if count("delete 1") != 0 {
		t.Fatal("deleted without a yes")
	}
	press('d')
	wait("the question", confirming)
	reads := count("list")
	press('y')
	wait("the delete and a fresh list", func() bool { return count("delete 1") == 1 && count("list") > reads && listed() })

	press('e')
	var form *tview.Form
	wait("the editor", func() bool {
		_, ok := a.ui.GetFocus().(*tview.InputField)
		if ok {
			_, page := a.pages.GetFrontPage()
			form = page.(*tview.Flex).GetItem(1).(*tview.Flex).GetItem(1).(*tview.Form)
		}
		return ok
	})
	reads = count("list")
	a.ui.QueueUpdateDraw(func() {
		form.GetFormItemByLabel("Real name ").(*tview.InputField).SetText("Alice")
		form.GetFormItemByLabel("Auto-join ").(*tview.InputField).SetText("#one, #two")
		form.GetFormItemByLabel("Perform ").(*tview.TextArea).SetText("MODE me +i", false)
		form.GetFormItemByLabel("Accept invalid certificates ").(*tview.Checkbox).SetChecked(true)
		button := form.GetButton(form.GetButtonIndex("Save"))
		button.InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone), func(tview.Primitive) {})
	})
	wait("the save and a fresh list", func() bool { return count("save 1") == 1 && count("list") > reads && listed() })
	got := <-saved
	if got.Realname != "Alice" || !got.AcceptInvalidCert || strings.Join(got.AutoJoinChannels, ",") != "#one,#two" || strings.Join(got.PerformCommands, "") != "MODE me +i" {
		t.Fatal("terminal network fields were not saved")
	}
}
