package tui

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/relay"
)

type optionWindow struct {
	onlyModified   bool
	app            *app
	rows           relay.OptionTable
	visible        []int
	table          *tview.Table
	filter, editor *tview.InputField
	detail, status *tview.TextView
	modified       *tview.Checkbox
	width          int
	busy           bool
	save           func()
}

func (a *app) optionTable(n *network, query string) {
	s, id, gen := n.relay, n.remote["core.weechat"], n.generation
	if id <= 0 {
		id = n.remote[a.selected.name]
	}
	if s == nil || id <= 0 {
		a.message("Wait for a WeeChat buffer")
		return
	}
	w, center := a.openOptionWindow(n.displayName(), query)
	valid := func() bool {
		if a.pages.GetPage("dialog") != center {
			return false
		}
		if n.generation != gen || n.relay != s {
			w.status.SetText("Connection changed. Reopen settings.")
			return false
		}
		return true
	}
	w.save = func() {
		if !valid() || w.busy || w.rows.Pending() == 0 {
			return
		}
		w.busy = true
		w.status.SetText("Applying changes…")
		rows := w.rows
		go func() {
			updated, err := rows.Apply(s, id)
			a.post(func() {
				w.busy = false
				if !valid() {
					return
				}
				w.rows = updated
				w.refresh()
				if err != nil {
					w.status.SetText(clean(err.Error()))
				} else {
					w.status.SetText("Changes verified in WeeChat.")
				}
			})
		}()
	}
	go func() {
		rows, msg := relay.LoadOptionTable(s, id)
		a.post(func() {
			if !valid() {
				return
			}
			w.rows = rows
			w.refresh()
			if msg != "" {
				w.status.SetText(msg)
			}
		})
	}()
}

func (w *optionWindow) selected() *relay.OptionRow {
	row, _ := w.table.GetSelection()
	if row <= 0 || row > len(w.visible) {
		return nil
	}
	return &w.rows[w.visible[row-1]]
}

func (w *optionWindow) describe() {
	if r := w.selected(); r != nil {
		info := r.Detail()
		if info != r.Name {
			info = r.Name + " · " + info
		}
		w.detail.SetText(clean(info))
		w.editor.SetText(r.Draft)
	} else {
		w.detail.SetText("")
		w.editor.SetText("")
	}
}

func (w *optionWindow) refresh() {
	old := w.selected()
	w.visible = w.visible[:0]
	w.table.Clear()
	headers := []string{"Option", "Type", "Value", "Default"}
	if w.width < 70 {
		headers = headers[:3]
	}
	for j, h := range headers {
		cell := tview.NewTableCell(h).SetStyle(w.app.normalStyle()).SetSelectable(false)
		w.table.SetCell(0, j, cell.SetAttributes(tcell.AttrBold))
	}
	nameWidth := max(10, min(49, w.width-32))
	valueWidth := max(7, (min(108, w.width)-nameWidth-15)/(len(headers)-2))
	selected := 1
	query := w.filter.GetText()
	for i := range w.rows {
		r := &w.rows[i]
		if !r.Matches(query, w.onlyModified) {
			continue
		}
		w.visible = append(w.visible, i)
		row := len(w.visible)
		if old == r {
			selected = row
		}
		mark := "  "
		if r.Modified() {
			mark = "* "
		}
		if r.Pending() {
			mark = "• "
		}
		name := mark + r.Name
		if w.width < 64 {
			_, name, _ = strings.Cut(name, ".")
			name = mark + name
		}
		values := []string{name, r.Type, r.Draft, r.DefaultText()}
		for j := range headers {
			limit := valueWidth
			if j == 0 {
				limit = nameWidth
			}
			cell := tview.NewTableCell(tview.Escape(truncateFSet(clean(values[j]), limit))).SetStyle(w.app.normalStyle())
			if j == 0 {
				cell.SetExpansion(1)
				if mark != "  " {
					cell.SetTextColor(tcell.ColorYellow)
				}
			}
			if j == 2 {
				if r.Type == "boolean" {
					color := tcell.ColorRed
					if r.Draft == "on" {
						color = tcell.ColorGreen
					}
					cell.SetTextColor(color)
				}
				cell.SetClickedFunc(func() bool { w.table.Select(row, 0); w.edit(); return true })
			}
			w.table.SetCell(row, j, cell)
		}
	}
	if len(w.visible) == 0 {
		selected = 0
	}
	w.table.Select(selected, 0)
	if len(w.rows) > 0 && len(w.visible) == 0 {
		w.detail.SetText("No matching options.")
	}
	if len(w.rows) > 0 && !w.busy {
		w.status.SetText(fmt.Sprintf("%d options · %d pending · * modified · • pending",
			len(w.visible), w.rows.Pending()))
	}
}

func (w *optionWindow) edit() {
	r := w.selected()
	if r == nil || w.busy || r.ReadOnly {
		return
	}
	if r.Type == "boolean" {
		if r.Draft == "on" {
			r.Draft = "off"
		} else {
			r.Draft = "on"
		}
		w.refresh()
		return
	}
	w.app.ui.SetFocus(w.editor)
}

func (w *optionWindow) key(e *tcell.EventKey) *tcell.EventKey {
	focus := w.app.ui.GetFocus()
	r := w.selected()
	if w.busy {
		if e.Key() == tcell.KeyEscape {
			w.app.dismiss()
		}
		return nil
	}
	if focus != w.table {
		switch e.Key() {
		case tcell.KeyEnter, tcell.KeyEscape, tcell.KeyTab, tcell.KeyDown, tcell.KeyCtrlS:
			if focus == w.editor && r != nil && !r.ReadOnly && e.Key() != tcell.KeyEscape {
				r.Draft = w.editor.GetText()
				w.refresh()
			}
			w.app.ui.SetFocus(w.table)
			w.describe()
			if e.Key() == tcell.KeyCtrlS {
				w.save()
			}
			return nil
		}
		return e
	}
	switch e.Key() {
	case tcell.KeyEscape:
		w.app.dismiss()
	case tcell.KeyCtrlS:
		w.save()
	case tcell.KeyTab:
		w.app.ui.SetFocus(w.filter)
	case tcell.KeyRune:
		switch e.Rune() {
		case '/':
			w.app.ui.SetFocus(w.filter)
		case 'm':
			w.modified.SetChecked(!w.modified.IsChecked())
		case ' ':
			if r != nil && r.Type == "boolean" {
				w.edit()
			}
		case 'r':
			if r != nil && !r.ReadOnly && r.HasDefault() {
				r.Draft = r.DefaultText()
				w.refresh()
			}
		default:
			return e
		}
	default:
		return e
	}
	return nil
}

func (a *app) openOptionWindow(label, query string) (*optionWindow, *tview.Flex) {
	a.clearChatSelection()
	w := &optionWindow{app: a, table: tview.NewTable().SetFixed(1, 0).SetSelectable(true, false),
		filter:   tview.NewInputField().SetLabel("Filter ").SetText(query),
		editor:   tview.NewInputField().SetLabel("Value "),
		modified: tview.NewCheckbox().SetLabel("Modified only ").SetUncheckedString("[ ]").SetCheckedString("[x]"),
		detail:   tview.NewTextView(), status: tview.NewTextView().SetText("Reading WeeChat options…")}
	bar := tview.NewFlex().AddItem(w.filter, 0, 1, false).AddItem(w.modified, 17, 0, false)
	const keys = "↑↓ Move  / Filter  m Modified  Enter Edit  Space Toggle  r Reset\n" +
		"Ctrl+S Apply to all clients  Esc Close"
	help := tview.NewTextView().SetText(keys)
	panel := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(bar, 1, 0, false).AddItem(w.table, 0, 1, true).
		AddItem(w.detail, 2, 0, false).AddItem(w.editor, 1, 0, false).
		AddItem(w.status, 1, 0, false).AddItem(help, 2, 0, false)
	// Flex normally leaves its padding transparent over the chat.
	panel.Box = tview.NewBox()
	panel.SetBorder(true).SetTitle(" WeeChat settings · " + tview.Escape(clean(label)) + " ")
	panel.SetBorderPadding(0, 0, 1, 1)
	box := tview.NewFlex().AddItem(nil, 0, 1, false).AddItem(panel, 108, 0, true).AddItem(nil, 0, 1, false)
	center := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(nil, 0, 1, false).AddItem(box, 32, 0, true).AddItem(nil, 0, 1, false)
	center.SetDrawFunc(func(_ tcell.Screen, x, y, width, height int) (int, int, int, int) {
		center.ResizeItem(box, min(32, height), 0)
		box.ResizeItem(panel, min(108, width), 0)
		if w.width != width {
			w.width = width
			draft := w.editor.GetText()
			w.refresh()
			if w.editor.HasFocus() {
				w.editor.SetText(draft)
			}
			help.SetText(keys)
			if width < 66 {
				help.SetText("/ Filter  m Modified  r Reset  Esc Close\nEnter Edit  Space Toggle  Ctrl+S Apply")
			}
		}
		return x, y, width, height
	})
	w.filter.SetChangedFunc(func(string) { w.refresh() })
	w.modified.SetChangedFunc(func(on bool) { w.onlyModified = on; w.refresh() })
	w.table.SetSelectionChangedFunc(func(int, int) { w.describe() })
	w.table.SetSelectedFunc(func(int, int) { w.edit() })
	panel.SetInputCapture(w.key)
	a.themePrimitive(center)
	w.table.SetBackgroundColor(a.backgroundColor())
	w.table.SetSelectedStyle(a.selectedStyle())
	a.pages.AddPage("dialog", center, true, true)
	a.ui.SetFocus(w.table)
	return w, center
}
