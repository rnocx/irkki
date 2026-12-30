package tui

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// screenRoot keeps mouse clicks inside an open dialog. The pages alone would
// pass a click beside the dialog on to the chat behind it, and an empty spot or
// a line of text in the dialog would take the keyboard. Escape then goes to a
// view that ignores it, and the dialog can't be closed.
type screenRoot struct{ *tview.Pages }

func (r screenRoot) MouseHandler() func(tview.MouseAction, *tcell.EventMouse, func(tview.Primitive)) (bool, tview.Primitive) {
	dialog := r.GetPage("dialog")
	if dialog == nil {
		return r.Pages.MouseHandler()
	}
	return func(action tview.MouseAction, e *tcell.EventMouse, setFocus func(tview.Primitive)) (bool, tview.Primitive) {
		return dialog.MouseHandler()(action, e, func(p tview.Primitive) {
			switch p.(type) {
			case *tview.Box, *tview.TextView:
				return // nothing to type into, so the keyboard stays put
			}
			setFocus(p)
		})
	}
}
