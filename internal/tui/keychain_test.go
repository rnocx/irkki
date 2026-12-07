package tui

import (
	"errors"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"strings"
	"sync"
	"testing"
	"time"
)

type testVault struct {
	mu      sync.Mutex
	values  map[string]string
	failure error
	writes  int
}

func (v *testVault) Get(k string) (string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	s, ok := v.values[k]
	if !ok {
		return "", credentials.ErrNotFound
	}
	return s, nil
}
func (v *testVault) Set(k, s string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.failure != nil {
		return v.failure
	}
	v.values[k] = s
	v.writes++
	return nil
}
func (v *testVault) Delete(k string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	delete(v.values, k)
	return nil
}
func runSim(t *testing.T, a *app) {
	t.Helper()
	s := tcell.NewSimulationScreen("UTF-8")
	s.Init()
	s.SetSize(110, 36)
	a.ui.SetScreen(s)
	ready := make(chan struct{})
	var once sync.Once
	a.ui.SetBeforeDrawFunc(func(tcell.Screen) bool { once.Do(func() { close(ready) }); return false })
	done := make(chan error, 1)
	go func() { done <- a.ui.Run() }()
	select {
	case <-ready:
	case <-time.After(3 * time.Second):
		t.Fatal("startup failed")
	}
	t.Cleanup(func() {
		if a.ctx.Err() == nil {
			a.ui.QueueUpdateDraw(a.shutdown)
		}
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("shutdown failed")
		}
	})
}
func waitSim(t *testing.T, a *app, check func() bool) {
	t.Helper()
	for until := time.Now().Add(3 * time.Second); time.Now().Before(until); {
		ok := false
		a.ui.QueueUpdateDraw(func() { ok = check() })
		if ok {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out waiting for form result")
}
func fillInjected(t *testing.T, a *app, token string) *tview.Form {
	t.Helper()
	a.connectionDialog()
	f := a.frontForm()
	if f == nil {
		t.Error("connection form missing")
		return nil
	}
	backend, ok := f.GetFormItemByLabel("Backend ").(*tview.DropDown)
	if !ok {
		t.Error("backend selector missing")
		return nil
	}
	for i := 0; i < backend.GetOptionCount(); i++ {
		backend.SetCurrentOption(i)
		if _, name := backend.GetCurrentOption(); name == "Injected API" {
			break
		}
	}
	if _, name := backend.GetCurrentOption(); name != "Injected API" {
		t.Error("Injected API backend missing")
		return nil
	}
	for _, item := range []struct{ label, value string }{
		{"Name ", "Injected"}, {"Account name ", "alice"}, {"API token ", token},
	} {
		field, ok := f.GetFormItemByLabel(item.label).(*tview.InputField)
		if !ok {
			t.Errorf("Injected API field %q missing", item.label)
			return nil
		}
		field.SetText(item.value)
	}
	remember, ok := f.GetFormItemByLabel("Save API token in " + a.storeName() + " ").(*tview.Checkbox)
	if !ok {
		t.Error("Injected credential checkbox missing")
		return nil
	}
	remember.SetChecked(true)
	return f
}
func TestConnectionSavesLongTokenAccountAndReloadsFromVault(t *testing.T) {
	vault := &testVault{values: map[string]string{}}
	a := newApp()
	a.keychain = vault
	runSim(t, a)
	token := strings.Repeat("token-data", 3000)
	a.ui.QueueUpdateDraw(func() {
		f := fillInjected(t, a, token)
		if f == nil {
			return
		}
		if f.GetFormItemByLabel("Nickname ") != nil || f.GetFormItemByLabel("Account username ") != nil {
			t.Error("Injected shows IRC-only fields")
		}
		pressButton(f, "Save")
	})
	waitSim(t, a, func() bool { return len(a.profiles) == 1 && !a.pages.HasPage("dialog") })
	var saved []core.Profile
	a.ui.QueueUpdateDraw(func() { saved = core.CloneProfiles(a.profiles) })
	if saved[0].AccountName != "alice" || !saved[0].RememberPassword {
		t.Fatal("account/storage option lost")
	}
	value, e := vault.Get(core.CredentialKey(saved[0], false))
	if e != nil || value != token {
		t.Fatal("long token not saved")
	}
	b := newApp()
	b.keychain = vault
	b.profiles = saved
	runSim(t, b)
	b.ui.QueueUpdateDraw(func() {
		b.connectionDialog()
		f := b.frontForm()
		f.GetFormItemByLabel("Saved").(*tview.DropDown).SetCurrentOption(1)
		if f.GetFormItemByLabel("Account name ").(*tview.InputField).GetText() != "alice" {
			t.Error("saved account not restored")
		}
		pressButton(f, "Save")
	})
	waitSim(t, b, func() bool { return !b.pages.HasPage("dialog") })
}
func TestKeychainFailureShowsErrorAndPreservesToken(t *testing.T) {
	a := newApp()
	a.keychain = &testVault{values: map[string]string{}, failure: errors.New("vault locked")}
	runSim(t, a)
	a.ui.QueueUpdateDraw(func() {
		if f := fillInjected(t, a, "secret-canary"); f != nil {
			pressButton(f, "Save")
		}
	})
	waitSim(t, a, func() bool { return a.frontForm() != nil && a.frontForm().GetFormItemByLabel("Error") != nil })
	a.ui.QueueUpdateDraw(func() {
		f := a.frontForm()
		if !strings.Contains(f.GetFormItemByLabel("Error").(*tview.TextView).GetText(true), "vault locked") {
			t.Error("keychain error hidden")
		}
		pressButton(f, "Back")
		f = a.frontForm()
		if f.GetFormItemByLabel("API token ").(*tview.InputField).GetText() != "secret-canary" {
			t.Error("token discarded after failure")
		}
		if len(a.profiles) != 0 {
			t.Error("failed profile saved")
		}
	})
}

func TestSavedCredentialHintInConnectionForm(t *testing.T) {
	a := newApp()
	defer a.cancel()
	a.profiles = []core.Profile{{ID: "saved", Name: "Injected", Backend: "injected", Address: "injected-irc.com:443", Nick: "irkki", RememberPassword: true}}
	a.connectionDialog()
	f := a.frontForm()
	saved := f.GetFormItemByLabel("Saved").(*tview.DropDown)
	saved.SetCurrentOption(1)
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(110, 36)
	rendered := func() string {
		screen.Clear()
		f.SetRect(0, 0, 110, 36)
		f.Draw(screen)
		var text strings.Builder
		for y := 0; y < 36; y++ {
			for x := 0; x < 110; x++ {
				r, _, _, _ := screen.GetContent(x, y)
				text.WriteRune(r)
			}
			text.WriteByte('\n')
		}
		return text.String()
	}
	password := f.GetFormItemByLabel("Session token ").(*tview.InputField)
	savedHint := "Saved in " + a.storeName()
	if password.GetText() != "" || !strings.Contains(rendered(), savedHint) {
		t.Fatal("saved credential not indicated", rendered())
	}
	address := f.GetFormItemByLabel("Server:port / URL ").(*tview.InputField)
	address.SetText("other.example:443")
	if !strings.Contains(rendered(), "Connection changed") {
		t.Fatal("stale destination hint")
	}
	address.SetText("injected-irc.com:443")
	if !strings.Contains(rendered(), savedHint) {
		t.Fatal("reuse hint not restored")
	}
	saved.SetCurrentOption(0)
	if strings.Contains(rendered(), savedHint) || strings.Contains(rendered(), "Connection changed") {
		t.Fatal("new connection retained saved indicator")
	}
}
