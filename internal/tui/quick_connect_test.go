package tui

import (
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/rnocx/irkki/internal/core"
)

func quickConnectFixture(t *testing.T) *app {
	a, _ := workflowFixture(t)
	runSim(t, a)
	// Port 1 refuses the connection, so nothing here leaves the machine.
	a.ui.QueueUpdate(func() {
		a.profiles = []core.Profile{
			{ID: "plain", Name: "Home IRC", Address: "127.0.0.1:1", Nick: "me", DisableTLS: true},
			{ID: "sasl", Name: "Account", Address: "127.0.0.1:1", Nick: "me", SASLUser: "me", DisableTLS: true},
			{ID: "saved", Name: "Stored", Address: "127.0.0.1:1", Nick: "me", SASLUser: "me", DisableTLS: true, RememberPassword: true},
			{ID: "a", Name: "Twin", Address: "127.0.0.1:1", Nick: "me"},
			{ID: "b", Name: "Twin", Address: "127.0.0.1:1", Nick: "me"},
		}
		a.keychain = &testVault{values: map[string]string{core.CredentialKey(a.profiles[2], false): "secret"}}
	})
	return a
}

func (a *app) networkByID(id string) *network {
	for _, n := range a.networks {
		if n.profile.ID == id {
			return n
		}
	}
	return nil
}

func TestConnectByProfileName(t *testing.T) {
	a := quickConnectFixture(t)
	a.ui.QueueUpdateDraw(func() {
		a.dispatch("/connect home irc")
		if n := a.networkByID("plain"); n == nil || a.selected.n != n || a.pages.HasPage("dialog") {
			t.Error("the saved profile should connect without a dialog")
		}
		a.dispatch("/connect stored")
	})
	waitSim(t, a, func() bool { n := a.networkByID("saved"); return n != nil && n.secret == "secret" })
}

func TestConnectByNameAsksForAMissingPassword(t *testing.T) {
	a := quickConnectFixture(t)
	a.ui.QueueUpdateDraw(func() {
		a.dispatch("/connect Account")
		if a.networkByID("sasl") != nil || !a.pages.HasPage("dialog") {
			t.Error("a password prompt should come before connecting")
			return
		}
		form := a.frontForm()
		form.GetFormItem(0).InputHandler()(tcell.NewEventKey(tcell.KeyRune, 'x', 0), nil)
		form.GetButton(0).InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, 0), nil)
		if n := a.networkByID("sasl"); n == nil || n.secret != "x" || a.pages.HasPage("dialog") {
			t.Error("the typed password should connect")
		}
	})
}

func TestConnectByNameRefusesUnclearNames(t *testing.T) {
	a := quickConnectFixture(t)
	a.ui.QueueUpdateDraw(func() {
		before := len(a.networks)
		for _, text := range []string{"/connect nowhere", "/connect Twin"} {
			a.dispatch(text)
			if len(a.networks) != before || a.pages.HasPage("dialog") {
				t.Errorf("%s should only explain itself", text)
			}
		}
	})
}

func TestConnectByNameKeepsALiveConnection(t *testing.T) {
	a := quickConnectFixture(t)
	a.ui.QueueUpdateDraw(func() {
		n := &network{profile: a.profiles[0], status: "connected", state: core.NewState("me"), views: map[string]*bufferView{}}
		n.state.Buffer("Server")
		a.networks = append(a.networks, n)
		a.dispatch("/connect Home IRC")
		if n.status != "connected" || n.generation != 0 || a.selected.n != n {
			t.Error("a live connection should be shown and left alone")
		}
	})
}

func TestTabCompletesProfileNames(t *testing.T) {
	a := quickConnectFixture(t)
	a.ui.QueueUpdateDraw(func() {
		a.input.setCompletion("/connect home", 13)
		a.complete()
		if got := a.input.GetText(); got != "/connect Home IRC" {
			t.Errorf("got %q", got)
		}
	})
}
