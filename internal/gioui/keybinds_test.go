//go:build cgo && !ci

package gioui

import (
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/rnocx/irkki/internal/keybind"
)

func TestKeybindingsDriveShortcutsAndCanBeEdited(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	find := func(name key.Name, mods key.Modifiers) bool {
		for _, s := range a.shortcuts() {
			if s.name == name && s.mods == mods {
				return true
			}
		}
		return false
	}
	for _, c := range []struct {
		n key.Name
		m key.Modifiers
	}{{"P", key.ModCtrl}, {"K", key.ModCtrl}, {key.NameUpArrow, key.ModCtrl}, {"M", key.ModCtrl | key.ModShift}, {"3", key.ModAlt}, {key.NameF2, 0}} {
		if !find(c.n, c.m) {
			t.Errorf("no default shortcut for %v+%v", c.m, c.n)
		}
	}
	a.mgr.Persist = true
	keys := keybind.Defaults(false)
	keys["switcher"] = []string{"F3"}
	if err := a.saveKeybindings(keys); err != nil {
		t.Fatal(err)
	}
	a.keys = keybind.Defaults(false)
	a.loadKeybindings()
	if !find(key.NameF3, 0) || find("P", key.ModCtrl) {
		t.Error("saved binding not in effect")
	}
	// The dialog validates what is typed.
	a.submit("/keybinds")
	if a.dlg == nil || a.dlg.title != "Keyboard shortcuts" {
		t.Fatalf("dialog %+v", a.dlg)
	}
	for i, r := range a.dlg.rows {
		if r.label == "Switch buffer" {
			a.dlg.rows[i].ed.SetText("A")
		}
	}
	action(t, a.dlg, "Save").run()
	if a.dlg == nil || !strings.Contains(a.dlg.err, "interfere") {
		t.Errorf("a bare letter should be refused")
	}
	action(t, a.dlg, "Restore defaults").run()
	action(t, a.dlg, "Save").run()
	if a.dlg != nil || !find("P", key.ModCtrl) {
		t.Errorf("defaults not restored: %+v", a.keys["switcher"])
	}
}

func TestHighlightWordsDialogUpdatesEveryNetwork(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.openHighlightWords()
	a.dlg.rows[0].ed.SetText("deploy, release")
	a.dlg.rows[1].ed.SetText("spammer!*@*")
	action(t, a.dlg, "Save").run()
	if got := strings.Join(a.mgr.Prefs.HighlightWords, "|"); got != "deploy|release" {
		t.Errorf("words %q", got)
	}
	for _, n := range a.networks() {
		if len(n.State.HighlightWords) != 2 {
			t.Errorf("%s words %v", n.Label(), n.State.HighlightWords)
		}
	}
	if len(a.mgr.Prefs.IgnoreRules) != 1 {
		t.Errorf("ignores %v", a.mgr.Prefs.IgnoreRules)
	}
}
