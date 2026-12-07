package tui

import "testing"

func TestSettingsSectionsResolveAliases(t *testing.T) {
	for name, want := range map[string]string{"theme": "appearance", "Keybinds": "keys", "connect": "connections", "width": "layout", "layout": "layout"} {
		s, ok := findSettingsSection(name)
		if !ok || s.name != want {
			t.Fatalf("%s -> %+v %v, want %s", name, s, ok, want)
		}
	}
	if _, ok := findSettingsSection("nonsense"); ok {
		t.Fatal("unknown section resolved")
	}
}

func TestSettingsCommandsOpenOneDialog(t *testing.T) {
	a := newApp()
	defer a.cancel()
	for _, text := range []string{"/settings", "/settings theme", "/theme", "/keybinds", "/connect", "/width", "/settings layout"} {
		if !a.settingsCommand(text) || !a.pages.HasPage("dialog") {
			t.Fatalf("%s did not open a dialog", text)
		}
		a.dismiss()
	}
	if a.settingsCommand("/width buffers 20") || a.settingsCommand("/join #x") {
		t.Fatal("non-settings command claimed")
	}
	a.settingsCommand("/settings nonsense")
	if a.pages.HasPage("dialog") {
		t.Fatal("unknown section opened a dialog")
	}
}

func TestSetWidthValidatesAndRemembersLayout(t *testing.T) {
	a := newApp()
	defer a.cancel()
	a.setWidth("buffers", "5")
	a.setWidth("nicks", "x")
	if a.widths != [2]int{23, 20} {
		t.Fatalf("invalid width applied: %v", a.widths)
	}
	a.setWidth("buffers", "30")
	a.showNicks = false
	a.saveLayout()
	if a.widths[0] != 30 || a.visual.Widths[0] != 30 || !a.visual.HideNicks || a.visual.HideBuffers {
		t.Fatalf("%v %+v", a.widths, a.visual)
	}
}

func TestHelpDialogOpensAndDescribesCommands(t *testing.T) {
	a := newApp()
	defer a.cancel()
	a.helpDialog("")
	if !a.pages.HasPage("dialog") {
		t.Fatal("help dialog missing")
	}
	a.dismiss()
	a.helpDialog("width")
	if a.pages.HasPage("dialog") {
		t.Fatal("single-command help should be a status line")
	}
}
