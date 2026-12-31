package tui

import (
	"fmt"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// clickEverywhere opens a dialog, clicks one cell and presses Escape, for cells
// all over the screen, and reports the cells after which Escape did nothing.
func clickEverywhere(t *testing.T, a *app, open func()) {
	t.Helper()
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(112, 24)
	a.pages.SetRect(0, 0, 112, 24)
	stuck := 0
	for y := 0; y < 24; y++ {
		for x := 0; x < 112; x += 7 {
			open()
			a.pages.Draw(screen)
			dialog := a.pages.GetPage("dialog")
			for _, action := range []tview.MouseAction{tview.MouseLeftDown, tview.MouseLeftUp, tview.MouseLeftClick} {
				e, action := a.chatMouse(tcell.NewEventMouse(x, y, tcell.ButtonNone, 0), action)
				if e != nil {
					screenRoot{a.pages}.MouseHandler()(action, e, func(p tview.Primitive) { a.ui.SetFocus(p) })
				}
			}
			if a.pages.GetPage("dialog") != dialog {
				a.afterDismiss = nil // a button opened another window
				a.dismiss()
				continue
			}
			for range 3 { // an open list, the form, then the window
				if !a.pages.HasPage("dialog") {
					break
				}
				if e := a.ui.GetInputCapture()(tcell.NewEventKey(tcell.KeyEscape, 0, 0)); e != nil {
					a.pages.InputHandler()(e, func(p tview.Primitive) { a.ui.SetFocus(p) })
				}
			}
			if a.pages.HasPage("dialog") {
				if stuck++; stuck <= 5 {
					t.Errorf("Escape does nothing after a click at %d,%d (focus %T)", x, y, a.ui.GetFocus())
				}
				a.afterDismiss = nil
				a.dismiss()
			}
		}
	}
	if stuck > 5 {
		t.Errorf("%d cells in all", stuck)
	}
}

func TestEscapeClosesSettingsAfterAnyClick(t *testing.T) {
	a := renderFixture(t)
	a.keychain = nil // Start and Stop would otherwise read the real one
	for _, page := range (&settingsScreen{a: a}).definitions() {
		t.Run(page.name, func(t *testing.T) {
			clickEverywhere(t, a, func() { a.settingsScreen(page.name).enter() })
		})
	}
}

func TestEscapeClosesOtherDialogsAfterAnyClick(t *testing.T) {
	a := renderFixture(t)
	for name, open := range map[string]func(){
		"form": func() {
			a.modal("Form", tview.NewForm().AddTextView("", "Text", 40, 3, false, true).AddCheckbox("On", true, nil).SetCancelFunc(a.dismiss))
		},
		"list": func() { a.listModal("List", tview.NewList().AddItem("One", "", 0, nil), 4) },
	} {
		t.Run(name, func(t *testing.T) { clickEverywhere(t, a, open) })
	}
}

func TestEscapeCancelsTheEditorsSettingsOpens(t *testing.T) {
	a := renderFixture(t)
	press := func(k tcell.Key, r rune) {
		if e := a.ui.GetInputCapture()(tcell.NewEventKey(k, r, 0)); e != nil {
			a.pages.InputHandler()(e, func(p tview.Primitive) { a.ui.SetFocus(p) })
		}
	}
	for section, open := range map[string]func(){"keys": a.keybindingDialog, "connections": a.connectionDialog} {
		t.Run(section, func(t *testing.T) {
			clickEverywhere(t, a, open)

			keys, profiles := fmt.Sprint(a.keys), len(a.profiles)
			a.settingsScreen(section).suspend(open)
			press(tcell.KeyTab, 0)
			press(tcell.KeyRune, 'x')
			editor := a.pages.GetPage("dialog")
			press(tcell.KeyEscape, 0)
			if p := a.pages.GetPage("dialog"); p == nil || p == editor {
				t.Fatal("Escape should go back to Settings")
			}
			if fmt.Sprint(a.keys) != keys || len(a.profiles) != profiles {
				t.Fatal("Escape kept the edits")
			}
			press(tcell.KeyEscape, 0)
			if a.pages.HasPage("dialog") {
				t.Fatal("Escape should close Settings")
			}
		})
	}
}
