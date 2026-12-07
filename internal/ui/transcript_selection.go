package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"
)

// A temporary plain-text surface keeps native text selection and copying without
// letting keystrokes or clipboard shortcuts mutate received chat messages.
type transcriptSelection struct {
	widget.Entry
	restore func()
}

func newTranscriptSelection(text string) *transcriptSelection {
	e := &transcriptSelection{}
	e.MultiLine = true
	e.Wrapping = fyne.TextWrapWord
	e.TextStyle.Monospace = true
	e.ExtendBaseWidget(e)
	e.SetText(text)
	return e
}
func (e *transcriptSelection) TypedRune(rune) {}
func (e *transcriptSelection) TypedKey(k *fyne.KeyEvent) {
	switch k.Name {
	case fyne.KeyEscape:
		if e.restore != nil {
			e.restore()
		}
	case fyne.KeyLeft, fyne.KeyRight, fyne.KeyUp, fyne.KeyDown, fyne.KeyHome, fyne.KeyEnd, fyne.KeyPageUp, fyne.KeyPageDown:
		e.Entry.TypedKey(k)
	}
}
func (e *transcriptSelection) TypedShortcut(s fyne.Shortcut) {
	switch s.(type) {
	case *fyne.ShortcutCopy, *fyne.ShortcutSelectAll:
		e.Entry.TypedShortcut(s)
	}
}
func (e *transcriptSelection) TappedSecondary(p *fyne.PointEvent) {
	clipboard := fyne.CurrentApp().Clipboard()
	items := []*fyne.MenuItem{
		fyne.NewMenuItem("Copy selection", func() { e.TypedShortcut(&fyne.ShortcutCopy{Clipboard: clipboard}) }),
		fyne.NewMenuItem("Select all", func() { e.TypedShortcut(&fyne.ShortcutSelectAll{}) }),
		fyne.NewMenuItem("Show formatted message", func() {
			if e.restore != nil {
				e.restore()
			}
		}),
	}
	widget.ShowPopUpMenuAtPosition(fyne.NewMenu("Chat text", items...), fyne.CurrentApp().Driver().CanvasForObject(e), p.AbsolutePosition)
}
