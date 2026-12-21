//go:build cgo && !ci

package gioui

import (
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
)

// shortcut is one global key binding.
type shortcut struct {
	name key.Name
	mods key.Modifiers
	run  func(a *App)
}

func (a *App) shortcuts() []shortcut {
	list := []shortcut{
		{"P", key.ModCtrl, func(a *App) { a.openSwitcher() }},
		{"N", key.ModCtrl, func(a *App) { a.openConnect("") }},
		{"G", key.ModCtrl, func(a *App) { a.nextUnread(false) }},
		{"Y", key.ModCtrl, func(a *App) { a.nextUnread(true) }},
		{"B", key.ModCtrl, func(a *App) { a.showBuffers = !a.showBuffers }},
		{"U", key.ModCtrl, func(a *App) { a.showNicks = !a.showNicks }},
		{"W", key.ModCtrl, func(a *App) { a.closeBuffer() }},
		{key.NameF5, 0, func(a *App) { a.step(-1) }},
		{key.NameF6, 0, func(a *App) { a.step(1) }},
		{key.NameLeftArrow, key.ModAlt, func(a *App) { a.step(-1) }},
		{key.NameRightArrow, key.ModAlt, func(a *App) { a.step(1) }},
		{"F", key.ModShortcut, func(a *App) { a.openSearch(false, "") }},
		{key.NameF2, 0, func(a *App) { a.openSettings("") }},
	}
	list = append(list, a.scriptKeyShortcuts()...)
	list = append(list, shortcut{"C", key.ModShortcut | key.ModShift, func(a *App) { a.copyNext = true }})
	for i := 1; i <= 9; i++ {
		i := i
		list = append(list, shortcut{key.Name(string(rune('0' + i))), key.ModAlt, func(a *App) {
			refs := a.allBuffers()
			if i-1 < len(refs) {
				a.selectBuffer(refs[i-1].net, refs[i-1].name)
			}
		}})
	}
	return list
}

// handleKeys drains the keyboard events this frame. It runs before any editor
// is laid out so that these bindings win over the editors' own filters.
func (a *App) handleKeys(gtx layout.Context) {
	overlay := a.overlayOpen()
	sc := a.shortcuts()
	filters := make([]event.Filter, 0, len(sc)+6)
	for _, s := range sc {
		filters = append(filters, key.Filter{Name: s.name, Required: s.mods})
	}
	filters = append(filters, key.Filter{Name: key.NameEscape})
	if !overlay && a.hasRowSelection() {
		filters = append(filters, key.Filter{Name: "C", Required: key.ModShortcut})
	}
	if a.switcher.open {
		filters = append(filters,
			key.Filter{Focus: &a.switcher.ed, Name: key.NameUpArrow},
			key.Filter{Focus: &a.switcher.ed, Name: key.NameDownArrow},
			key.Filter{Focus: &a.switcher.ed, Name: "P", Required: key.ModCtrl})
	} else if !overlay {
		filters = append(filters,
			key.Filter{Focus: &a.input, Name: "V", Required: key.ModShortcut},
			key.Filter{Focus: &a.input, Name: key.NameTab, Optional: key.ModShift},
			key.Filter{Focus: &a.input, Name: key.NameUpArrow},
			key.Filter{Focus: &a.input, Name: key.NameDownArrow},
			key.Filter{Focus: &a.input, Name: key.NamePageUp},
			key.Filter{Focus: &a.input, Name: key.NamePageDown},
		)
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		a.dispatchKey(gtx, ke, sc, overlay)
	}
}

func (a *App) dispatchKey(gtx layout.Context, ke key.Event, sc []shortcut, overlay bool) {
	if ke.Name == "C" && ke.Modifiers == key.ModShortcut && !overlay && a.hasRowSelection() {
		a.copyRowSelection(gtx)
		return
	}
	if ke.Name == key.NameEscape {
		if !overlay && a.hasRowSelection() {
			a.clearRowSelection()
			return
		}
		switch {
		case a.prompt != nil:
			a.closePrompt(true)
		case a.dlg != nil:
			a.dismissDialog()
		case a.scripts.ui.open:
			a.closeScripts()
		case a.settings.open:
			a.closeSettings()
		case a.search.open:
			a.closeSearch()
		case a.notice != nil:
			a.notice = nil
			a.wantFocus = true
		case a.connect.open:
			a.closeConnect()
		case a.switcher.open:
			a.closeSwitcher()
		}
		return
	}
	if a.switcher.open {
		s := &a.switcher
		switch {
		case ke.Name == key.NameUpArrow:
			s.sel = max(0, s.sel-1)
			return
		case ke.Name == key.NameDownArrow:
			s.sel = min(len(s.results)-1, s.sel+1)
			return
		case ke.Name == "P" && ke.Modifiers.Contain(key.ModCtrl):
			a.closeSwitcher()
			return
		}
	}
	for _, s := range sc {
		if s.name == ke.Name && ke.Modifiers.Contain(s.mods) && (s.mods != 0 || ke.Modifiers == 0) {
			// Alt+Left/Right and the like must not fire while an overlay owns
			// the keyboard, except the ones that toggle overlays.
			if overlay && !(ke.Name == "N" || ke.Name == "P") {
				return
			}
			s.run(a)
			return
		}
	}
	if overlay {
		return
	}
	switch ke.Name {
	case "V":
		if ke.Modifiers.Contain(key.ModShortcut) {
			a.requestPaste()
		}
	case key.NameTab:
		a.tabComplete(ke.Modifiers.Contain(key.ModShift))
	case key.NameUpArrow:
		a.historyStep(-1)
	case key.NameDownArrow:
		a.historyStep(1)
	case key.NamePageUp, key.NamePageDown:
		if n, _ := a.currentBuffer(); n != nil {
			v := n.view(a.sel.name)
			if ke.Name == key.NamePageUp {
				v.list.ScrollBy(-0.8)
			} else {
				v.list.ScrollBy(0.8)
			}
		}
	}
}

// tabComplete completes the word at the caret: a nick, channel or command.
func (a *App) tabComplete(back bool) {
	text := a.input.Text()
	_, caret := a.input.Selection()
	out, pos, ok := a.comp.complete(text, caret, back, a.completionCandidates)
	if !ok {
		return
	}
	a.input.SetText(out)
	a.input.SetCaret(pos, pos)
}

// historyStep walks the per-buffer input history. -1 goes to older lines.
func (a *App) historyStep(dir int) {
	n, _ := a.currentBuffer()
	if n == nil {
		return
	}
	v := n.view(a.sel.name)
	if len(v.history) == 0 {
		return
	}
	switch {
	case dir < 0 && v.histIdx == -1:
		v.histScratch = a.input.Text()
		v.histIdx = len(v.history) - 1
	case dir < 0 && v.histIdx > 0:
		v.histIdx--
	case dir > 0 && v.histIdx >= 0:
		v.histIdx++
	default:
		return
	}
	text := v.histScratch
	if v.histIdx >= len(v.history) {
		v.histIdx = -1
	} else {
		text = v.history[v.histIdx]
	}
	a.input.SetText(text)
	end := len([]rune(text))
	a.input.SetCaret(end, end)
}

// submitInput sends the input line and clears it.
func (a *App) submitInput() {
	text := a.input.Text()
	a.input.SetText("")
	if strings.TrimSpace(text) == "" {
		return
	}
	if a.sel.net == nil {
		// Mentions is read-only; commands still work.
		if !strings.HasPrefix(text, "/") {
			a.localNotice("Mentions is read-only. Select a channel to talk.")
			return
		}
	}
	a.submit(text)
}

var _ widget.Editor
