package tui

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func (a *app) connectionActions(connection *tview.Form, actions []*tview.Button) {
	menu := tview.NewForm()
	names := []string{}
	for _, button := range actions {
		names = append(names, button.GetLabel())
	}
	choice := tview.NewDropDown().SetLabel("Action ").SetOptions(names, nil).SetCurrentOption(0)
	menu.AddFormItem(choice)
	back := func() { a.dismiss(); a.modal("Connection", connection) }
	menu.AddButton("Open", func() {
		index, _ := choice.GetCurrentOption()
		if index < 0 || index >= len(actions) {
			return
		}
		a.dismiss()
		button := actions[index]
		button.InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, 0), func(p tview.Primitive) { a.ui.SetFocus(p) })
		if !a.pages.HasPage("dialog") {
			a.modal("Connection", connection)
		}
	}).AddButton("Back", back)
	menu.SetCancelFunc(back)
	a.modal("Connection actions", menu)
}

func (a *app) connectionError(err error, connection *tview.Form) {
	errorForm := tview.NewForm().AddTextView("Error", clean(err.Error()), 54, 6, false, true)
	back := func() { a.dismiss(); a.modal("Connection", connection) }
	errorForm.AddButton("Back", back).SetCancelFunc(back)
	a.modal("Could not save connection", errorForm)
}
