//go:build !noweb

package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relayapi"
)

func TestRelayArgsRoundTrip(t *testing.T) {
	for _, line := range []string{
		"api 9000 127.0.0.1",
		"api 9000 127.0.0.1 -trust-proxy -otr",
		"api 9000 ::1 -read-only -no-status",
		"api 9000 127.0.0.1 -chat-only -sync-reads",
		"api 9000 127.0.0.1 -commands -queries",
		"api 9000 0.0.0.0 -allow-plain",
		"api 9000 127.0.0.1 -chat-only -channel=#b -channel=#a -network=n -server=s",
		"tls.api 9000 /tmp/c.pem /tmp/k.pem 100.64.0.1 -moderate",
	} {
		want, err := relayConfig(strings.Fields(line))
		if err != nil {
			t.Fatal(line, err)
		}
		args := relayArgs(want)
		got, err := relayConfig(args)
		if err != nil || !slices.Equal(relayArgs(got), args) {
			t.Fatal(line, args, err)
		}
		if got.Address != want.Address || got.ReadOnly != want.ReadOnly || got.Commands != want.Commands || got.Moderate != want.Moderate ||
			got.Queries != want.Queries || got.OTR != want.OTR || got.SyncReads != want.SyncReads || got.TrustProxy != want.TrustProxy ||
			got.NoStatus != want.NoStatus || got.AllowPlain != want.AllowPlain || !slices.Equal(got.Channels, want.Channels) {
			t.Fatalf("%s became %v", line, args)
		}
	}
}

func TestRelaySettingsPages(t *testing.T) {
	a, _ := workflowFixture(t)
	// The suite shares one config file, so start from no listener.
	if err := core.UpdateConfig(func(c *core.Config) error { c.RelayListener = nil; return nil }); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"relay", "access", "web"} {
		s := a.settingsScreen(name)
		if s.pages[s.current].name != name || s.form.GetFormItemCount() == 0 {
			t.Fatal(name, s.pages[s.current].name, s.form.GetFormItemCount())
		}
		if name == "relay" {
			// An incomplete listener is not written.
			cert := s.form.GetFormItem(2).(*tview.InputField)
			cert.SetText("/tmp/c.pem")
			s.commits[2]()
			if !strings.HasPrefix(s.note, "Not saved yet") {
				t.Fatal(s.note)
			}
			if _, ok, _, _ := savedRelay(); ok {
				t.Fatal("saved an incomplete listener")
			}
		}
		if name == "access" {
			private := s.form.GetFormItem(1).(*tview.Checkbox)
			pressKey := func(i int) {
				s.form.GetFormItem(i).InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, 0), func(tview.Primitive) {})
			}
			pressKey(0) // Read only
			c, _, _, err := savedRelay()
			if err != nil || !c.ReadOnly || c.Commands || private.IsChecked() {
				t.Fatal("read only", c.ReadOnly, c.Commands, private.IsChecked(), err)
			}
			pressKey(0)
			if c, _, _, _ = savedRelay(); c.ReadOnly || !c.Commands || !c.Queries || !private.IsChecked() {
				t.Fatal("back", c.ReadOnly, c.Commands, c.Queries)
			}
		}
		a.dismiss()
	}
}

func TestRelaySettingsNeverWidenAccess(t *testing.T) {
	a, _ := workflowFixture(t)
	save := func(line string) {
		args := strings.Fields(line)
		if err := core.UpdateConfig(func(c *core.Config) error { c.RelayListener = args; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	saved := func() relayapi.Config {
		c, _, _, err := savedRelay()
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	enter := tcell.NewEventKey(tcell.KeyEnter, 0, 0)
	ignore := func(tview.Primitive) {}

	save("api 9000 127.0.0.1 -chat-only")
	s := a.settingsScreen("access")
	s.form.GetFormItem(0).InputHandler()(enter, ignore)
	s.form.GetFormItem(0).InputHandler()(enter, ignore)
	if c := saved(); c.ReadOnly || c.Commands || c.Moderate || c.Queries {
		t.Fatal("read only off again granted more", relayArgs(c))
	}
	a.dismiss()

	// A filter that can't be saved stays visible, and a click commits it.
	save("api 9000 127.0.0.1 -otr")
	s = a.settingsScreen("access")
	only := s.form.GetFormItem(7).(*tview.InputField)
	if only.GetLabel() != "Only channels " {
		t.Fatal(only.GetLabel())
	}
	only.Focus(func(tview.Primitive) {})
	only.SetText("#only")
	only.Blur()
	if !strings.HasPrefix(s.problem, "Not saved yet") || !strings.Contains(s.extra.GetText(false), "Not saved yet") {
		t.Fatal(s.problem, s.extra.GetText(false))
	}
	// Turning private chats off takes OTR with it.
	s.form.GetFormItem(1).InputHandler()(enter, ignore)
	if c := saved(); c.Queries || c.OTR {
		t.Fatal(relayArgs(c))
	}
	a.dismiss()

	save("api 9000 127.0.0.1 -read-only -bogus")
	a.native.config = relayapi.Config{Address: "127.0.0.1:9000"}
	a.relayCommand([]string{"restart"})
	if a.native.starting || !strings.Contains(a.statusBase, "invalid") {
		t.Fatal("started an older listener", a.statusBase)
	}
	save("api 9000 127.0.0.1")
}

func TestConsoleKeepsSecretsOutOfErrors(t *testing.T) {
	a, _ := consoleFixture(t)
	for _, line := range []string{"/relay add api 9000 -password=hunter2secret", "/relay add api 9000 -hunter2secret"} {
		a.send(line)
	}
	if got := consoleText(a); !strings.Contains(got, "unknown option") || strings.Contains(got, "hunter2secret") {
		t.Fatal(got)
	}
}

func TestSettingsStartWithoutAPasswordSaysSo(t *testing.T) {
	a, _ := workflowFixture(t)
	a.keychain = &testVault{values: map[string]string{}}
	if err := core.UpdateConfig(func(c *core.Config) error { c.RelayListener = []string{"api", "9000"}; return nil }); err != nil {
		t.Fatal(err)
	}
	runSim(t, a)
	for _, page := range []string{"relay", "web"} {
		var s *settingsScreen
		a.ui.QueueUpdateDraw(func() {
			a.dismiss()
			s = a.settingsScreen(page)
			pressButton(s.form, "Start")
		})
		waitSim(t, a, func() bool {
			return strings.Contains(s.note, "password") && s.extra.GetText(true) == "Stopped"
		})
	}
}
