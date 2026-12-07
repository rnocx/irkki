package ui

import (
	"encoding/json"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/keybind"
	"strings"
	"testing"
)

func TestDesktopConnectionAndNicklistShortcuts(t *testing.T) {
	v := featureView(t)
	v.selectBuffer("#go")
	before := v.nickPanel.Visible()
	v.input.TypedShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyU, Modifier: fyne.KeyModifierControl})
	if v.nickPanel.Visible() == before {
		t.Fatal("Ctrl+U did not toggle the nicklist")
	}
	before = v.nickPanel.Visible()
	v.input.TypedShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyN, Modifier: fyne.KeyModifierControl})
	if v.nickPanel.Visible() != before {
		t.Fatal("Ctrl+N changed nicklist visibility")
	}
	connections := false
	visitWidgets(v.w.Canvas().Overlays().Top(), func(o fyne.CanvasObject) {
		if label, ok := o.(*widget.Label); ok && label.Text == "Connections" {
			connections = true
		}
	})
	if !connections {
		t.Fatal("Ctrl+N did not open Connections")
	}
}

func TestCustomDesktopShortcutReplacesDefaultAndRestores(t *testing.T) {
	v := featureView(t)
	keys := keybind.Defaults(false)
	keys["buffers"] = []string{"Alt+B"}
	data, _ := json.Marshal(keys)
	v.app.Preferences().SetString("keybindings", string(data))
	v.installShortcuts()
	before := v.buffersCollapsed
	if v.handleShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyB, Modifier: fyne.KeyModifierControl}) {
		t.Fatal("old shortcut active")
	}
	if !v.handleShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyB, Modifier: fyne.KeyModifierAlt}) || v.buffersCollapsed == before {
		t.Fatal("new shortcut inactive")
	}
	v.installShortcuts()
	if !v.handleShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyB, Modifier: fyne.KeyModifierAlt}) {
		t.Fatal("saved binding not restored")
	}
}
func TestPrivatePresenceAndWhoisDetails(t *testing.T) {
	v := featureView(t)
	v.openQuery("bob")
	for _, line := range []string{":s 730 alex :bob!user@host", ":s 311 alex bob user host * :Bob Example", ":s 330 alex bob account :logged in", ":s 301 alex bob :gone for lunch"} {
		m, _ := irc.Parse(line)
		v.event(irc.Event{Message: m})
	}
	if !strings.Contains(v.subtitle.Text, "Online") {
		t.Fatal(v.subtitle.Text)
	}
	details := v.userInfoText("bob")
	for _, want := range []string{"account", "Bob Example", "gone for lunch", "user@host"} {
		if !strings.Contains(details, want) {
			t.Fatal(details)
		}
	}
	m, _ := irc.Parse(":s 731 alex :bob")
	v.event(irc.Event{Message: m})
	if !strings.Contains(v.subtitle.Text, "Offline") {
		t.Fatal(v.subtitle.Text)
	}
}
