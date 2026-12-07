package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"testing"
)

func TestTranscriptSelectionCopyAndReadOnly(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	e := newTranscriptSelection("hello 世界\nsecond line")
	original := e.Text
	e.TypedShortcut(&fyne.ShortcutSelectAll{})
	e.TypedShortcut(&fyne.ShortcutCopy{Clipboard: a.Clipboard()})
	if a.Clipboard().Content() != original {
		t.Fatal("selected text did not copy")
	}
	a.Clipboard().SetContent("replacement")
	e.TypedShortcut(&fyne.ShortcutPaste{Clipboard: a.Clipboard()})
	e.TypedShortcut(&fyne.ShortcutCut{Clipboard: a.Clipboard()})
	e.TypedRune('x')
	e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyBackspace})
	e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyReturn})
	if e.Text != original {
		t.Fatal("chat text became editable")
	}
	restored := false
	e.restore = func() { restored = true }
	e.TypedKey(&fyne.KeyEvent{Name: fyne.KeyEscape})
	if !restored {
		t.Fatal("Escape did not restore formatted chat")
	}
}
