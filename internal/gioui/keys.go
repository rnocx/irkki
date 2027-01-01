//go:build cgo && !ci

package gioui

import (
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/rnocx/irkki/internal/completion"
	"github.com/rnocx/irkki/internal/relay"
)

// shortcut is one global key binding.
type shortcut struct {
	name key.Name
	mods key.Modifiers
	run  func(a *App)
}

func (a *App) shortcuts() []shortcut {
	// These stay fixed: they are the terminal client's keys, which the desktop
	// client has always answered to as well.
	list := []shortcut{
		{"G", key.ModCtrl, func(a *App) { a.nextUnread(false) }},
		{"Y", key.ModCtrl, func(a *App) { a.nextUnread(true) }},
		{key.NameF5, 0, func(a *App) { a.step(-1) }},
		{key.NameF6, 0, func(a *App) { a.step(1) }},
		{key.NameLeftArrow, key.ModAlt, func(a *App) { a.step(-1) }},
		{key.NameRightArrow, key.ModAlt, func(a *App) { a.step(1) }},
	}
	// The rest follow the configured key bindings (/keybinds).
	list = append(list, a.boundShortcuts()...)
	list = append(list, a.scriptKeyShortcuts()...)
	// Copies the whole buffer. It cannot be Ctrl+Shift+C: that opens Connections.
	list = append(list, shortcut{"L", key.ModShortcut | key.ModShift, func(a *App) { a.copyNext = true }})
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
	if !overlay && a.input.SelectionLen() == 0 && (a.hasRowSelection() || a.selectedRowText() != "") {
		filters = append(filters, key.Filter{Name: "C", Required: key.ModShortcut})
	}
	if a.connect.open && a.dlg == nil {
		filters = append(filters, key.Filter{Name: "F", Required: key.ModShortcut})
		if !gtx.Focused(&a.connect.form.channels) { // the autojoin box needs its own arrows
			filters = append(filters, key.Filter{Name: key.NameUpArrow}, key.Filter{Name: key.NameDownArrow})
		}
	}
	switch {
	case a.switcher.open:
	case a.scripts.ui.open && gtx.Focused(&a.scripts.ui.editor):
		// Tab belongs to the source being edited; Shift+Tab still leaves it.
		filters = append(filters, key.Filter{Name: key.NameTab, Required: key.ModShift})
	case overlay || !gtx.Focused(&a.input):
		// Tab walks the controls in reading order; without this filter it
		// would go to whatever Gio finds next.
		filters = append(filters, key.Filter{Name: key.NameTab, Optional: key.ModShift})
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
	if ke.Name == "C" && ke.Modifiers == key.ModShortcut && !overlay && a.input.SelectionLen() == 0 && a.hasRowSelection() {
		a.copyRowSelection(gtx)
		return
	}
	if ke.Name == "C" && ke.Modifiers == key.ModShortcut && !overlay && a.input.SelectionLen() == 0 && a.copyRowText(gtx) {
		return
	}
	if ke.Name == key.NameEscape {
		if !overlay && a.hasRowSelection() {
			a.clearRowSelection()
			a.wantFocus = true
			return
		}
		switch {
		case a.prompt != nil:
			a.closePrompt(true)
		case a.menu != nil:
			a.closeMenu()
		case a.browser.open:
			a.closeBrowser()
		case a.netstat.open:
			a.closeNetstatus()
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
			a.connectEscape()
		case a.switcher.open:
			a.closeSwitcher()
		case a.onHelp():
			a.helpEscape()
		default:
			a.wantFocus = true // from a button back to the message box
		}
		return
	}
	if a.connect.open && a.dlg == nil && !a.switcher.open && a.connectKey(ke) {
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
		if s.name == ke.Name && ke.Modifiers == s.mods {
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
		if ke.Name == key.NameTab && !a.switcher.open && ke.Modifiers&^key.ModShift == 0 {
			a.tabStop(gtx, ke.Modifiers.Contain(key.ModShift))
		}
		return
	}
	if a.onHelp() && a.helpKey(gtx, ke) {
		return
	}
	switch ke.Name {
	case "V":
		if ke.Modifiers.Contain(key.ModShortcut) {
			a.requestPaste()
		}
	case key.NameTab:
		a.tabKey(gtx, ke)
	case key.NameUpArrow:
		a.historyStep(-1)
	case key.NameDownArrow:
		a.historyStep(1)
	case key.NamePageUp:
		a.pageTranscript(-1)
	case key.NamePageDown:
		a.pageTranscript(1)
	}
}

// pageTranscript moves the list on screen by a page. -1 goes up.
func (a *App) pageTranscript(dir int) {
	v := a.historyView()
	if a.onConsole() {
		v = &a.console.view // the list on screen, whoever is typed to
	}
	if v != nil {
		// A fifth of the page stays on screen to keep your place. The list
		// clamps an offset past either end on the next frame.
		v.list.Position.Offset += dir * v.pageHeight * 4 / 5
		v.list.Position.BeforeEnd = true
	}
}

// tabComplete completes the word at the caret: a nick, channel or command.
func (a *App) tabComplete(back bool) {
	text := a.input.Text()
	_, caret := a.input.Selection()
	if a.remoteComp.Cycle(text, caret, back) {
		a.applyRemoteCompletion()
		return
	}
	a.remoteComp = nil
	_, names := a.savedNetworks()
	if a.inHostWindow() {
		names = nil
	}
	// The host's window knows nothing of this computer's saved networks.
	if a.remoteComp = completion.Profiles(text, caret, names); a.remoteComp != nil && !a.inHostWindow() {
		a.applyRemoteCompletion()
		return
	}
	if n := a.sel.net; n != nil && n.Relay != nil && !n.Profile.WeeChat.LocalCompletion {
		if id := n.WeeChatBufferID(a.sel.name); id > 0 && !(a.comp.active && text == a.comp.lastOut && caret == a.comp.lastPos) {
			if a.completionBusy {
				return
			}
			a.completionBusy = true
			a.completionRequest++
			req, sel, gen, client, commands := a.completionRequest, a.sel, n.Gen, n.Relay, a.commandNames()
			go func() {
				state, _ := relay.CompleteInput(client, id, text, caret, false, commands)
				a.update(func() {
					if req != a.completionRequest {
						return
					}
					a.completionBusy = false
					_, pos := a.input.Selection()
					if a.sel != sel || gen != n.Gen || n.Relay != client || n.WeeChatBufferID(sel.name) != id || a.input.Text() != text || pos != caret {
						return
					}
					if state == nil {
						a.localCompletion(text, caret, back)
						return
					}
					if back {
						state.Index = len(state.Matches) - 1
					}
					a.comp.reset()
					a.remoteComp = state
					a.applyRemoteCompletion()
				})
			}()
			return
		}
	}
	a.localCompletion(text, caret, back)
}

func (a *App) resetCompletion() {
	a.comp.reset()
	a.remoteComp = nil
	a.completionRequest++
	a.completionBusy = false
}

func (a *App) applyRemoteCompletion() {
	out, pos := a.remoteComp.Apply()
	a.input.SetText(out)
	a.input.SetCaret(pos, pos)
}

func (a *App) localCompletion(text string, caret int, back bool) {
	out, pos, ok := a.comp.complete(text, caret, back, a.completionCandidates)
	if !ok {
		return
	}
	a.input.SetText(out)
	a.input.SetCaret(pos, pos)
}

// historyStep walks the per-buffer input history. -1 goes to older lines.
func (a *App) historyStep(dir int) {
	v := a.historyView()
	if v == nil || len(v.history) == 0 {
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
	a.noteTyped()
}

// submitInput sends the input line and clears it.
func (a *App) submitInput() {
	if a.onHelp() {
		a.useHelp()
		return
	}
	text := a.input.Text()
	if strings.TrimSpace(text) == "" {
		a.input.SetText("")
		return
	}
	// An Enter that only acknowledges a hold still counts as using the window.
	if a.onConsole() {
		a.homeUses++
	}
	if a.holdSwapped(text) {
		return
	}
	if a.holdRebound() {
		return
	}
	if a.holdOnSubmit(text) {
		return
	}
	if n, _ := a.currentBuffer(); n != nil {
		n.view(a.sel.name).typedFor = ""
	}
	a.input.SetText("")
	if a.sel.net == nil && !a.onConsole() {
		// Mentions is read-only; commands still work.
		if !strings.HasPrefix(text, "/") {
			a.localNotice("Mentions is read-only. Select a channel to talk.")
			return
		}
	}
	a.submit(text)
}

var _ widget.Editor

// connectKey handles the keys of the Connections window: Up and Down move
// through the list, Ctrl+F goes to the filter. It reports whether it used the key.
func (a *App) connectKey(ke key.Event) bool {
	switch {
	case ke.Name == key.NameUpArrow && ke.Modifiers == 0:
		a.moveSel(-1)
	case ke.Name == key.NameDownArrow && ke.Modifiers == 0:
		a.moveSel(1)
	case ke.Name == "F" && ke.Modifiers == key.ModShortcut:
		a.focusTag = &a.connect.filter
	default:
		return false
	}
	return true
}
