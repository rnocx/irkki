//go:build cgo && !ci

package gioui

import (
	"strings"
	"testing"

	"gioui.org/io/key"
)

func (r *keyRig) helpCommand() string { i, _ := r.a.helpPane.view.Selected(); return i.Name }

func TestHelpViewFiltersAndHandsTheCommandToChat(t *testing.T) {
	r := newKeyRig(t)
	a := r.a
	chat := a.sel
	if chat.net == nil {
		t.Fatal("the demo should open on a buffer")
	}
	rows := len(a.sidebarRows())
	r.open(func() { a.input.SetText("half a thought"); a.submit("/help") })
	if !a.onHelp() || len(a.sidebarRows()) != rows+1 || !r.focused(&a.input) {
		t.Fatalf("selected %v", a.sel)
	}
	first := r.helpCommand()
	r.key(key.NameDownArrow, 0)
	if r.helpCommand() == first {
		t.Fatal("Down should move the selection")
	}
	r.key(key.NameTab, 0)
	if a.helpPane.view.Section() != "Chat" || !r.focused(&a.input) {
		t.Fatalf("Tab opened %s", a.helpPane.view.Section())
	}
	r.key(key.NameTab, key.ModShift)
	r.typ("ban")
	if r.helpCommand() != "/ban" {
		t.Fatalf("filtering selected %s", r.helpCommand())
	}
	r.key(key.NameReturn, 0)
	if a.sel != chat || a.input.Text() != "/ban " {
		t.Fatalf("Enter left %q in %v", a.input.Text(), a.sel)
	}
	r.key(key.NameUpArrow, 0)
	if a.input.Text() != "half a thought" {
		t.Fatalf("draft lost: %q", a.input.Text())
	}
	// The filter is still there on the way back. Escape clears it, then leaves.
	r.open(func() { a.input.SetText(""); a.selectBuffer(nil, helpView) })
	if a.input.Text() != "ban" {
		t.Fatalf("filter = %q", a.input.Text())
	}
	r.key(key.NameEscape, 0)
	if !a.onHelp() || a.input.Text() != "" || len(a.helpPane.view.Matches()) < 20 {
		t.Fatal("the first Escape should clear the filter")
	}
	r.key(key.NameEscape, 0)
	if a.sel != chat {
		t.Fatal("the second Escape should go back")
	}
	r.open(func() { a.selectBuffer(nil, helpView); a.closeBuffer() })
	if a.sel != chat || len(a.sidebarRows()) != rows {
		t.Fatal("closing Help should take it off the sidebar")
	}
}

func TestHelpViewKeepsTheSelectionOnScreen(t *testing.T) {
	r := newKeyRig(t)
	a := r.a
	r.open(func() { a.submit("/help") })
	visible := func(step string) {
		t.Helper()
		at, section := 0, ""
		for i, item := range a.helpPane.view.Matches() {
			if item.Section != section {
				section = item.Section
				at++
			}
			if i == a.helpPane.view.Cursor() {
				break
			}
			at++
		}
		if p := a.helpPane.list.Position; at < p.First || at >= p.First+p.Count {
			t.Fatalf("%s: row %d is outside %d+%d", step, at, p.First, p.Count)
		}
	}
	for range a.helpPane.view.Matches() {
		r.key(key.NameDownArrow, 0)
		visible("down to " + r.helpCommand())
	}
	for range a.helpPane.view.Matches() {
		r.key(key.NameUpArrow, 0)
		visible("up to " + r.helpCommand())
	}
}

func TestHelpViewNamesOneCommand(t *testing.T) {
	r := newKeyRig(t)
	a := r.a
	chat := a.sel
	r.open(func() { a.submit("/help nonsense") })
	if a.sel != chat {
		t.Fatal("an unknown command should only explain itself")
	}
	r.open(func() { a.submit("/help topic") })
	if !a.onHelp() || r.helpCommand() != "/topic" {
		t.Fatalf("selected %s", r.helpCommand())
	}
	r.key(key.NameReturn, 0)
	if !strings.HasPrefix(a.input.Text(), "/topic") {
		t.Fatalf("message box = %q", a.input.Text())
	}
}
