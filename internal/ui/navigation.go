package ui

import (
	"fmt"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/keybind"
	"sort"
	"strings"
)

func (v *view) selectBuffer(target string) {
	v.clearReviewBack()
	if v.workspace != nil {
		v.workspace.closePane()
	}
	target = v.canonical(target)
	if target != v.target {
		v.emitTyping(v.typingSender.Stop())
		v.drafts[v.target] = v.input.Text
		v.target = target
		v.completionRequest++
		v.completionBusy = false
		v.input.setTextAtEnd(v.drafts[target])
		v.historyIndex = -1
		v.completion = nil
		v.rendering = true
		v.search.SetText("")
		v.rendering = false
		v.divider = 0
		if v.counts.Unread(target) > 0 {
			for _, line := range v.history[target] {
				if line.Unread {
					v.divider = line.ID
					break
				}
			}
		}
	}
	v.render()
	v.scroll.ScrollToBottom()
	if v.isForegroundView() {
		v.markRead(target)
		if v.workspace != nil {
			// markRead skips this when nothing was unread, but a switch still
			// has to move the sidebar selection and tab label.
			v.workspace.refreshTab(v)
			v.workspace.selectionChanged()
		}
	}
}
func (v *view) jumpBuffer(target string) {
	target = v.canonical(target)
	if v.workspace != nil {
		v.workspace.activate(v)
		if v.workspace.unified {
			v.workspace.reveal(v)
			delete(v.hidden, target)
			v.saveBufferState()
			v.selectBuffer(target)
			v.workspace.refreshTree()
			return
		}
	}
	if v.hidden[target] {
		delete(v.hidden, target)
		v.saveBufferState()
		v.sidebar.Refresh()
	}
	for i, ch := range v.visibleBuffers() {
		if v.roster.Same(ch, target) {
			if v.target == ch {
				v.selectBuffer(ch)
			} else {
				v.sidebar.UnselectAll()
				v.sidebar.Select(i)
			}
			return
		}
	}
}
func (v *view) cycleBuffer(delta int) {
	if v.workspace != nil && v.workspace.unified {
		v.workspace.cycleBuffer(delta)
		return
	}
	buffers := v.visibleBuffers()
	for i, ch := range buffers {
		if ch == v.target {
			v.jumpBuffer(buffers[(i+delta+len(buffers))%len(buffers)])
			return
		}
	}
}
func (v *view) nextUnread() {
	if v.workspace != nil && v.workspace.unified {
		v.workspace.nextUnread()
		return
	}
	buffers := v.visibleBuffers()
	start := 0
	for i, ch := range buffers {
		if ch == v.target {
			start = i
		}
	}
	for n := 1; n <= len(buffers); n++ {
		ch := buffers[(start+n)%len(buffers)]
		if v.counts.Unread(ch) > 0 {
			v.jumpBuffer(ch)
			return
		}
	}
}
func (v *view) openQuery(nick string) {
	defer func() { v.requestHistory(nick, false) }()
	if nick == "" {
		return
	}
	v.ensureBuffer(nick, false)
	v.openRemoteQuery(nick)
	v.jumpBuffer(nick)
	v.w.Canvas().Focus(v.input)
}

// openRemoteQuery makes a relay open the conversation too, Injected and WeeChat
// alike. Until it does, the session has no buffer for that person and OTR, which
// both of them run on their side, has nothing to attach to.
func (v *view) openRemoteQuery(nick string) {
	rc, ok := v.client.(*relayCommands)
	if !ok || !v.ready || !(core.IsInjectedBackend(v.backendKind()) || v.backendKind() == "weechat") || isChannel(nick) || strings.ContainsAny(nick, " \r\n\x00,:") {
		return
	}
	go func() { _ = rc.input("Server", "/query "+nick) }()
}
func (v *view) ensureBuffer(s string, selectIt bool) {
	v.monitorPrivate(s, true)
	v.reopenClosedBuffer(s)
	for _, ch := range v.channels {
		if v.roster.Same(ch, s) {
			if selectIt {
				v.jumpBuffer(ch)
			}
			return
		}
	}
	v.channels = append(v.channels, s)
	v.saveBufferState()
	v.sidebar.Refresh()
	if v.workspace != nil {
		v.workspace.refreshTree()
	}
	if selectIt {
		v.jumpBuffer(s)
	}
}

// A subsequence matcher keeps fuzzy navigation predictable without a dependency.
func fuzzyMatch(query, candidate string) (int, bool) { return core.FuzzyMatch(query, candidate) }
func (v *view) quickSwitcher() {
	if v.workspace != nil && v.workspace.unified {
		v.workspace.quickSwitcher()
		return
	}
	input := newChatEntry()
	input.SetPlaceHolder("Find a buffer…")
	results := []string{}
	chosen := 0
	var popup dialog.Dialog
	list := widget.NewList(func() int { return len(results) }, func() fyne.CanvasObject { return widget.NewLabel("") }, func(i widget.ListItemID, o fyne.CanvasObject) {
		name := results[i]
		if n := v.counts.Unread(name); n > 0 {
			name += fmt.Sprintf("  ·  %d unread", n)
		}
		o.(*widget.Label).SetText(name)
	})
	goTo := func() {
		if len(results) == 0 {
			return
		}
		target := results[chosen]
		popup.Hide()
		v.jumpBuffer(target)
		v.w.Canvas().Focus(v.input)
	}
	list.OnSelected = func(i widget.ListItemID) { chosen = i }
	input.history = func(delta int) {
		if len(results) > 0 {
			chosen = max(0, min(len(results)-1, chosen+delta))
			list.Select(chosen)
		}
	}
	input.OnChanged = func(q string) {
		results = nil
		for _, ch := range v.visibleBuffers() {
			if _, ok := fuzzyMatch(q, ch); ok {
				results = append(results, ch)
			}
		}
		sort.SliceStable(results, func(i, j int) bool {
			a, _ := fuzzyMatch(q, results[i])
			b, _ := fuzzyMatch(q, results[j])
			return a > b
		})
		chosen = 0
		list.UnselectAll()
		list.Refresh()
		if len(results) > 0 {
			list.Select(0)
		}
	}
	input.OnSubmitted = func(string) { goTo() }
	popup = dialog.NewCustom("Jump to buffer", "Cancel", container.NewBorder(input, widget.NewButton("Open selected buffer", goTo), nil, nil, list), v.w)
	popup.Resize(fyne.NewSize(440, 340))
	input.OnChanged("")
	popup.Show()
	v.w.Canvas().Focus(input)
}
func (v *view) showMentions() {
	if v.workspace != nil && v.workspace.unified {
		v.workspace.openMentions()
		return
	}
	v.mentionSeenThrough = v.nextID
	v.updateMentionButton()
	query := widget.NewEntry()
	query.SetPlaceHolder("Filter mentions…")
	refs := []mentionRef{}
	var popup dialog.Dialog
	list := widget.NewList(func() int { return len(refs) }, func() fyne.CanvasObject { l := widget.NewLabel(""); l.Truncation = fyne.TextTruncateEllipsis; return l }, func(i widget.ListItemID, o fyne.CanvasObject) {
		ref := refs[i]
		line, ok := v.findLine(ref)
		if !ok {
			return
		}
		o.(*widget.Label).SetText(line.At.Format("15:04") + "  " + ref.Buffer + "  <" + line.Author + "> " + line.Text)
	})
	list.OnSelected = func(i widget.ListItemID) {
		ref := refs[i]
		popup.Hide()
		v.jumpBuffer(ref.Buffer)
		for _, o := range v.feed.Objects {
			if box, ok := o.(*messageBox); ok && box.line.ID == ref.ID {
				v.scroll.ScrollToOffset(fyne.NewPos(0, o.Position().Y))
				break
			}
		}

	}
	empty := widget.NewLabel("No mentions yet")
	query.OnChanged = func(q string) {
		refs = nil
		for _, ref := range v.mentions {
			if line, ok := v.findLine(ref); ok && strings.Contains(strings.ToLower(ref.Buffer+" "+line.Author+" "+line.Text), strings.ToLower(q)) {
				refs = append(refs, ref)
			}
		}
		list.Refresh()
		if len(refs) == 0 {
			empty.Show()
		} else {
			empty.Hide()
		}
	}
	popup = dialog.NewCustom("Mentions", "Close", container.NewBorder(query, nil, nil, nil, container.NewStack(list, container.NewCenter(empty))), v.w)
	popup.Resize(fyne.NewSize(700, 400))
	query.OnChanged("")
	popup.Show()
	v.w.Canvas().Focus(query)
}
func (v *view) findLine(ref mentionRef) (chatLine, bool) {
	lines := v.history[ref.Buffer]
	for i := range lines {
		if lines[i].ID == ref.ID {
			return lines[i], true
		}
	}
	return chatLine{}, false
}
func (v *view) toggleSearch() {
	if v.workspace != nil {
		if v.workspace.pane == "find" {
			v.workspace.closePane()
		} else {
			v.openReview("Search", "", false)
		}
		return
	}
	if v.searchBar.Visible() {
		v.search.SetText("")
		v.searchBar.Hide()
		v.renderLines()
		v.w.Canvas().Focus(v.input)
	} else {
		v.searchBar.Show()
		v.w.Canvas().Focus(v.search)
	}
}
func (v *view) handleShortcut(s fyne.Shortcut) bool {
	if fn := v.shortcutHandlers[s.ShortcutName()]; fn != nil {
		fn()
		return true
	}
	return false
}
func (v *view) installShortcuts() {
	remove := func(other *view) {
		for _, shortcut := range other.boundShortcuts {
			v.w.Canvas().RemoveShortcut(shortcut)
		}
		other.boundShortcuts = nil
		other.shortcutHandlers = map[string]func(){}
	}
	if v.workspace != nil {
		for _, network := range v.workspace.networks {
			remove(network.view)
		}
	} else {
		remove(v)
	}
	v.shortcutHandlers = map[string]func(){}
	actions := v.bindingActions()
	keys := v.configuredKeys()
	for name, bindings := range keys {
		fn := actions[name]
		if fn == nil {
			continue
		}
		for _, text := range bindings {
			stroke, err := keybind.Parse(text)
			if err != nil {
				continue
			}
			shortcut := desktopShortcut(stroke)
			v.boundShortcuts = append(v.boundShortcuts, shortcut)
			v.shortcutHandlers[shortcut.ShortcutName()] = fn
			v.w.Canvas().AddShortcut(shortcut, func(fyne.Shortcut) { fn() })
		}
	}
	v.installScriptKeys()
	v.installViewMenu(keys)
}
