package tui

import (
	"slices"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func (a *app) studioPane() *tview.Flex {
	d := &a.studio
	pane := tview.NewFlex().SetDirection(tview.FlexRow)
	d.pane = pane
	box := tview.NewBox().SetBackgroundColor(a.backgroundColor())
	box.SetDrawFunc(func(screen tcell.Screen, x, y, w, h int) (int, int, int, int) {
		a.drawStudio(screen, x, y, w, h)
		return x, y, w, h
	})
	if d.tab == "Editor" && (d.preview != nil || d.editor != nil) {
		pane.AddItem(box, 3, 0, false)
		if d.preview != nil {
			d.preview.SetBackgroundColor(a.backgroundColor())
			pane.AddItem(d.preview, 0, 1, false)
		} else {
			a.themePrimitive(d.editor)
			pane.AddItem(d.editor, 0, 1, false)
		}
	} else {
		pane.AddItem(box, 0, 1, false)
	}
	return pane
}

func (a *app) studioActions() []studioAction {
	d := &a.studio
	if d.tab == "Editor" {
		if d.preview != nil {
			return []studioAction{{"Back", func() { d.preview = nil; a.showStudio("Local") }}}
		}
		if d.editor != nil {
			actions := []studioAction{{"Apply & reload", a.applyScript}, {"Revert", func() { d.editor.SetText(d.source.Text, false); d.modified = false; d.note = "" }}, {"Try event", a.tryScript}, {"Events", func() { a.showStudio("Events") }}}
			if d.previous != nil && d.previous.Name == d.source.Name {
				actions = append(actions, studioAction{"Previous", func() { d.editor.SetText(d.previous.Text, false); d.note = "Previous source · apply to restore" }})
			}
			return actions
		}
	}
	var actions []studioAction
	if d.index < len(d.rows) {
		actions = slices.Clone(d.rows[d.index].actions)
	}
	if d.tab == "WeeChat" {
		return append(actions, studioAction{"Refresh", func() { a.showStudio("WeeChat") }})
	}
	if d.tab == "Browse" {
		actions = append(actions, studioAction{"Refresh", func() { a.scriptCommand("/script available") }})
	}
	return actions
}

func (a *app) drawStudio(screen tcell.Screen, x, y, w, h int) {
	d := &a.studio
	d.hits = nil
	if h < 1 || w < 1 {
		return
	}
	paint := func(col, row int, label string, color tcell.Color, run func()) int {
		if col >= w || row >= h {
			return col
		}
		label = clean(label)
		size := min(w-col, cellWidth(tview.Escape(label)))
		tview.Print(screen, tview.Escape(label), x+col, y+row, size, tview.AlignLeft, color)
		if run != nil {
			d.hits = append(d.hits, studioHit{x + col, y + row, size, run})
		}
		return col + size
	}
	fg, accent := tc(a.palette.Foreground), a.accentColor()
	stripe := func(row int) {
		for i := 0; i < w; i++ {
			screen.SetContent(x+i, y+row, ' ', nil, a.selectedStyle())
		}
	}
	stripe(0)
	col := 1
	if w >= 59 {
		col = paint(col, 0, "Scripts   ", accent, nil)
	}
	for _, tab := range a.studioTabs() {
		label := tab
		if w < 47 {
			label = label[:3]
			if w < 28 {
				label = label[:1]
			}
		}
		ink := fg
		if d.tab == tab {
			label = "[" + label + "]"
			ink = accent
		}
		col = paint(col, 0, label, ink, func() {
			a.selectStudioTab(tab)
		}) + 1
	}
	hint := "Tab/Shift+Tab"
	if d.tab == "Editor" && d.preview == nil && d.editor != nil {
		hint = "Shift+Tab"
	}
	if at := w - 8 - len(hint); at > col {
		paint(at, 0, hint, a.dimColor(), nil)
	}
	if w >= 6 {
		paint(w-6, 0, map[bool]string{true: "−", false: "+"}[d.big], accent, func() { d.big = !d.big; a.relayout() })
		paint(w-3, 0, "×", accent, a.hideStudio)
	}
	col = 1
	actions := a.studioActions()
	if d.action >= len(actions) {
		d.action = 0
	}
	start := 0
	width := 0
	for i := 0; i <= d.action && i < len(actions); i++ {
		width += cellWidth(actions[i].label) + 4
	}
	for width > w && start < d.action {
		width -= cellWidth(actions[start].label) + 4
		start++
	}
	for i, act := range actions {
		if i < start {
			continue
		}
		label := act.label
		ink := accent
		if i == d.action && (d.tab != "Editor" || d.chooseAction || d.preview != nil) {
			label = "[" + label + "]"
			ink = fg
		}
		col = paint(col, 1, label, ink, act.run) + 2
	}
	detail := d.note
	if d.tab == "Editor" {
		if detail == "" {
			switch {
			case d.preview != nil:
				detail = d.previewName + " · read-only"
			case d.editor != nil:
				detail = d.source.Name + " · saved · " + d.source.Path
				if d.modified {
					detail = d.source.Name + " · modified"
				}
			default:
				detail = "Select an installed script in Local and choose Edit."
			}
		}
	} else {
		if len(d.rows) == 0 && detail == "" {
			detail = map[string]string{"Local": "No installed scripts. Open Browse to find scripts.", "Browse": "No new scripts or updates.", "Events": "No callbacks recorded yet."}[d.tab]
		}
		if d.index < len(d.rows) && detail == "" {
			detail = d.rows[d.index].detail
		}
		first := 3
		if (d.tab == "Local" || d.tab == "Browse") && h >= 7 && len(d.rows) > 0 {
			paint(2, first, "Script           State           Version Description", a.dimColor(), nil)
			first++
		}
		count := max(0, h-first)
		top := max(0, min(d.index-count/2, len(d.rows)-count))
		for i := top; i < min(len(d.rows), top+count); i++ {
			row := first + i - top
			label := "  " + d.rows[i].text
			if i == d.index {
				stripe(row)
				label = "› " + d.rows[i].text
			}
			paint(0, row, label, fg, nil)
			d.hits = append(d.hits, studioHit{x, y + row, w, func() { d.index = i; d.action = 0; d.note = "" }})
		}
	}
	if a.scriptBusy {
		detail = "Working…"
	}
	paint(1, 2, detail, a.rankColor(3), nil)
}

func (a *app) studioMouse(x, y int, action tview.MouseAction) bool {
	d := &a.studio
	if d.tab == "Editor" {
		_, top, _, _ := d.pane.GetRect()
		if y >= top+3 {
			return false
		}
	}
	switch action {
	case tview.MouseLeftDown:
		for _, hit := range d.hits {
			if y == hit.y && x >= hit.x && x < hit.x+hit.w {
				hit.run()
				break
			}
		}
	case tview.MouseScrollUp:
		d.move(-1)
	case tview.MouseScrollDown:
		d.move(1)
	}
	return true
}

func (d *scriptStudio) move(delta int) {
	d.index = max(0, min(len(d.rows)-1, d.index+delta))
	d.note = ""
	d.action = 0
}

// studioTabKey switches tabs with Tab and Shift+Tab. macOS takes Ctrl+Left and
// Ctrl+Right for its desktops, so those can't be the only keys.
func (a *app) studioTabKey(key tcell.Key) bool {
	switch key {
	case tcell.KeyTab:
		a.stepStudioTab(1)
	case tcell.KeyBacktab:
		a.stepStudioTab(-1)
	default:
		return false
	}
	return true
}

// stepStudioTab moves delta tabs along. It shows the Editor as it was left:
// opening the picked script can fail, and that would block the way past it.
func (a *app) stepStudioTab(delta int) {
	tabs := a.studioTabs()
	i := max(0, slices.Index(tabs, a.studio.tab))
	tab := tabs[(i+delta+len(tabs))%len(tabs)]
	if tab == "Browse" {
		a.selectStudioTab(tab)
		return
	}
	a.showStudio(tab)
}

func (a *app) studioKey(e *tcell.EventKey) bool {
	d := &a.studio
	key := e.Key()
	if key >= tcell.KeyF7 && key <= tcell.KeyF9 && e.Modifiers() == 0 && a.keys.Match(terminalStroke(e)) == "" {
		for id, k := range d.keys {
			if k != terminalStroke(e).Key {
				continue
			}
			if id == "events" {
				a.showStudio("Events")
			} else if owner, cmd, ok := strings.Cut(id, " "); ok {
				a.ownedCommand(owner, cmd)
			}
			return true
		}
	}
	if !d.open {
		return false
	}
	if key == tcell.KeyEscape || key == tcell.KeyCtrlW && a.ui.GetFocus() != d.editor {
		a.hideStudio()
		return true
	}
	if e.Modifiers()&tcell.ModCtrl != 0 && (key == tcell.KeyLeft || key == tcell.KeyRight) {
		if key == tcell.KeyRight {
			a.stepStudioTab(1)
		} else {
			a.stepStudioTab(-1)
		}
		return true
	}
	if d.tab == "Editor" {
		if d.preview != nil && a.ui.GetFocus() == d.preview {
			return a.studioTabKey(key)
		}
		if d.editor != nil && a.ui.GetFocus() == d.editor {
			// Tab indents here unless an action is being chosen.
			if (key == tcell.KeyBacktab || d.chooseAction) && a.studioTabKey(key) {
				return true
			}
			if key == tcell.KeyCtrlSpace {
				d.chooseAction = !d.chooseAction
				d.action = 0
				return true
			}
			if d.chooseAction {
				actions := a.studioActions()
				switch key {
				case tcell.KeyLeft:
					d.action = max(0, d.action-1)
				case tcell.KeyRight:
					d.action = min(len(actions)-1, d.action+1)
				case tcell.KeyEnter:
					d.chooseAction = false
					actions[d.action].run()
				default:
					d.chooseAction = false
					return false
				}
				return true
			}
			if key == tcell.KeyCtrlT {
				a.tryScript()
				return true
			}
			if key == tcell.KeyCtrlS {
				a.applyScript()
				return true
			}
			return false
		}
	}
	if a.input.GetText() != "" || a.ui.GetFocus() == a.tree {
		return false
	}
	if a.studioTabKey(key) {
		return true
	}
	switch key {
	case tcell.KeyUp:
		d.move(-1)
	case tcell.KeyDown:
		d.move(1)
	case tcell.KeyLeft:
		d.action = max(0, d.action-1)
	case tcell.KeyRight:
		d.action = min(max(0, len(a.studioActions())-1), d.action+1)
	case tcell.KeyEnter:
		if actions := a.studioActions(); d.action < len(actions) {
			actions[d.action].run()
		}
	default:
		return false
	}
	return true
}
