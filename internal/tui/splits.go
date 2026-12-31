package tui

import (
	"strconv"
	"strings"
	"time"

	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/core"
)

func (a *app) splitControls(w int) string {
	if w < 18 {
		return ""
	}
	if isMentions(a.splitSelection) {
		return "×"
	}
	if w >= 34 {
		return "Change  Focus  ×"
	}
	return "Focus  ×"
}

func (a *app) splitCommand(text string) bool {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return false
	}
	switch fields[0] {
	case "/layout":
		if a.classic() {
			a.bufferLayoutDialog()
		} else {
			a.message("Buffer layouts require Classic")
		}
		return true
	case "/split":
		if len(fields) == 1 && a.classic() {
			a.bufferLayoutDialog()
			return true
		}
		if len(fields) > 3 {
			a.message("Usage: /split [horizontal|vertical] [buffer]")
			return true
		}
		horizontal := a.splitHorizontal
		bufferName := ""
		if len(fields) > 1 {
			switch fields[1] {
			case "horizontal":
				horizontal = true
			case "vertical":
				horizontal = false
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
		if !ok || (a.classic() && target == a.selected) {
			a.message("Choose another buffer with /split [buffer]")
			return true
		}
		if a.splitSelection.n == nil {
			a.splitActive = a.classic()
		}
		a.splitHorizontal = horizontal
		a.splitSelection = target
		a.emitLayout()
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
		a.emitLayout()
		a.relayout()
		a.render()
		return true
	}
	return false
}

// focusSplit makes the inactive pane active without changing either pane's
// physical location. Classic uses the same path as selecting a visible buffer
// from the tree. The bordered layout swaps the two chat widgets in place.
func (a *app) focusSplit() {
	if isHelp(a.selected) {
		a.leaveHelp()
		return
	}
	if a.splitSelection.n == nil || isMentions(a.splitSelection) {
		return
	}
	if a.classic() {
		a.jumpTo(a.splitSelection)
		return
	}
	a.dropTarget() // while the composer still holds the line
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
			if !n.hides(b.Name) && (b.Name == name || n.bufferPath(b.Name) == name) {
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
			if candidate != a.selected && !n.hides(b.Name) {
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
	if isConsole(a.splitSelection) {
		b = a.consoleTranscript()
	}
	a.nickCtx = a.splitSelection
	a.prepareRows(b.Entries, a.splitChat)
	lines := make([]string, 0, len(b.Entries))
	hideEvents := a.eventsHidden(a.splitSelection)
	var previous time.Time
	for _, e := range a.displayEntries(b.Entries, "", hideEvents) {
		if hideEvents && e.Kind.Hideable() {
			continue
		}
		if core.DayChanged(previous, e.At) {
			lines = append(lines, a.dayLine(e.At))
		}
		previous = e.At
		lines = append(lines, a.entryText(e))
	}
	label := n.displayName() + " / " + n.bufferPath(b.Name)
	if a.classic() {
		if a.badgeShown(n, b) {
			unread, highlights := a.badgeCounts(n, b)
			badge := strconv.Itoa(unread)
			if highlights > 0 {
				badge += "!"
			}
			label = badge + " " + label
		}
		if b.Topic != "" {
			label += "  " + appearance.Plain(b.Topic)
		}
	}
	title := tview.Escape(clean(label))
	a.splitChat.SetTitle(" " + title + " ")
	a.splitChat.SetText(strings.Join(lines, "\n"))
	a.splitChat.ScrollToEnd()
}
