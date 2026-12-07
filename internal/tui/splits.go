package tui

import (
	"strconv"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rivo/tview"
)

func (a *app) splitCommand(text string) bool {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return false
	}
	switch fields[0] {
	case "/split":
		if len(fields) > 3 {
			a.message("Usage: /split [horizontal|vertical] [buffer]")
			return true
		}
		bufferName := ""
		if len(fields) > 1 {
			switch fields[1] {
			case "horizontal":
				a.splitHorizontal = true
			case "vertical":
				a.splitHorizontal = false
			default:
				bufferName = fields[1]
			}
		}
		if len(fields) > 2 {
			bufferName = fields[2]
		}
		var target selection
		var ok bool
		if bufferName != "" {
			target, ok = a.findSplitSelection(bufferName)
		} else if a.splitSelection.n != nil {
			target, ok = a.splitSelection, true
		} else {
			target, ok = a.nextSplitSelection()
		}
		if !ok {
			a.message("Choose another buffer with /split [buffer]")
			return true
		}
		if a.splitSelection.n == nil {
			a.splitActive = false
		}
		a.splitSelection = target
		a.relayout()
		a.render()
		a.saveLayout()
		a.message("Split opened · /focus switches panes · /unsplit closes it")
		return true
	case "/focus":
		if len(fields) > 2 {
			a.message("Usage: /focus [mentions]")
			return true
		}
		if len(fields) == 2 {
			if fields[1] != "mentions" || !a.mentionsWindowFor() {
				a.message("Usage: /focus [mentions]")
				return true
			}
			if isMentions(a.splitSelection) {
				a.message("Mentions is read-only and cannot become the active split")
				return true
			}
			a.selectBuffer(a.mentionsSelection())
			return true
		}
		if a.splitSelection.n == nil {
			a.message("No split is open")
			return true
		}
		a.focusSplit()
		return true
	case "/unsplit":
		if len(fields) != 1 {
			a.message("Usage: /unsplit")
			return true
		}
		a.splitSelection = selection{}
		a.splitActive = false
		a.relayout()
		a.render()
		return true
	}
	return false
}

// focusSplit makes the inactive pane active without changing either pane's
// physical location. The chat widgets are swapped as logical roles only; the
// existing flex keeps each buffer where the user saw it.
func (a *app) focusSplit() {
	if a.splitSelection.n == nil || isMentions(a.splitSelection) {
		return
	}
	current := a.selected
	currentView := a.view(current)
	currentView.Draft = a.input.GetText()
	currentView.Row, currentView.Column = a.chat.GetScrollOffset()
	a.chat, a.splitChat = a.splitChat, a.chat
	a.selected, a.splitSelection = a.splitSelection, current
	a.splitActive = !a.splitActive
	a.input.SetText(a.view(a.selected).Draft)
	a.render()
	a.refreshTyping()
	a.ui.SetFocus(a.input)
}

func (a *app) inInactiveSplit(x, y int) bool {
	if a.splitChat == nil {
		return false
	}
	rx, ry, rw, rh := a.splitChat.GetRect()
	return x >= rx && x < rx+rw && y >= ry && y < ry+rh
}

func (a *app) findSplitSelection(name string) (selection, bool) {
	if strings.EqualFold(name, mentionsName) && a.mentionsWindowFor() {
		return a.mentionsSelection(), true
	}
	if number, err := strconv.Atoi(name); err == nil && number > 0 {
		list := a.jumpList()
		if number <= len(list) {
			return list[number-1], true
		}
	}
	for _, n := range a.networks {
		for _, b := range n.state.Buffers {
			if b.Name == name || n.bufferPath(b.Name) == name {
				return selection{n, b.Name}, true
			}
		}
	}
	return selection{}, false
}

func (a *app) nextSplitSelection() (selection, bool) {
	if a.mentionsWindowFor() && !isMentions(a.selected) {
		return a.mentionsSelection(), true
	}
	for _, n := range a.networks {
		for _, b := range n.state.Buffers {
			candidate := selection{n, b.Name}
			if candidate != a.selected {
				return candidate, true
			}
		}
	}
	return selection{}, false
}

func (a *app) renderSplit() {
	if a.splitSelection.n == nil || a.splitChat == nil {
		return
	}
	n := a.splitSelection.n
	if isMentions(a.splitSelection) {
		entries := a.mentionEntries()
		a.nickCtx = selection{}
		a.prepareRows(entries, a.splitChat)
		lines := []string{}
		if len(entries) == 0 {
			lines = append(lines, "No mentions yet. Lines that mention you in any network show up here.")
		}
		var previous time.Time
		for _, entry := range entries {
			if !previous.IsZero() && core.DayChanged(previous, entry.At) {
				lines = append(lines, a.dayLine(entry.At))
			}
			previous = entry.At
			lines = append(lines, a.entryText(entry))
		}
		a.splitChat.SetTitle(" Irkki / " + mentionsName + " · read-only ")
		a.splitChat.SetText(strings.Join(lines, "\n"))
		a.splitChat.ScrollToEnd()
		return
	}
	b := n.state.Buffer(a.splitSelection.name)
	a.nickCtx = a.splitSelection
	a.prepareRows(b.Entries, a.splitChat)
	lines := make([]string, 0, len(b.Entries))
	hideEvents := a.eventsHidden(a.splitSelection)
	var previous time.Time
	for _, e := range b.Entries {
		if hideEvents && e.Kind.Hideable() {
			continue
		}
		if core.DayChanged(previous, e.At) {
			lines = append(lines, a.dayLine(e.At))
		}
		previous = e.At
		lines = append(lines, a.entryText(e))
	}
	title := tview.Escape(clean(n.displayName() + " / " + n.bufferPath(b.Name)))
	a.splitChat.SetTitle(" " + title + " ")
	a.splitChat.SetText(strings.Join(lines, "\n"))
	a.splitChat.ScrollToEnd()
}
