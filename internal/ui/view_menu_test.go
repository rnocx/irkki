package ui

import (
	"testing"

	"fyne.io/fyne/v2/test"
)

func TestViewMenuTracksActiveNetworkAndShortcuts(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	s := newWorkspace(a)
	defer s.w.Close()

	first := s.active.view
	first.profile.Name = "Libera"
	serverLine(t, first, ":alex JOIN #go")
	first.selectBuffer("#go")
	if first.title.Text != "#go" {
		t.Fatalf("channel title = %q", first.title.Text)
	}
	if !first.showNetworks.Checked || !first.showMembers.Checked {
		t.Fatal("visible panels were not checked")
	}

	second := makeView(a, s.w)
	s.attach(second)
	s.activate(second)
	if s.w.MainMenu() != second.viewMenu || !second.showMembers.Disabled {
		t.Fatal("View menu did not switch to the active network")
	}
	second.showNetworks.Action()
	s.activate(first)
	if s.w.MainMenu() != first.viewMenu || first.showNetworks.Checked {
		t.Fatal("View menu did not reflect a sidebar collapsed on another network")
	}

	a.Preferences().SetString("keybindings", `{"buffers":["Alt+J"],"nicks":[]}`)
	first.installShortcuts()
	if first.showNetworks.Shortcut == nil || first.showMembers.Shortcut != nil {
		t.Fatal("View menu did not reflect customized shortcuts")
	}
	first.input.TypedShortcut(first.showNetworks.Shortcut)
	if !first.showNetworks.Checked || !first.bufferPanel.Visible() {
		t.Fatal("keyboard toggle did not reopen the sidebar and update its checkmark")
	}
}
