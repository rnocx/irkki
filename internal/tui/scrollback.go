package tui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/gdamore/tcell/v2"

	"github.com/rnocx/irkki/internal/appearance"
)

func (a *app) transcript() *transcriptCache {
	c := a.chatCache
	if !a.classic() || c == nil || c.selected != a.selected || isVirtual(a.selected) {
		return nil
	}
	return c
}

func (c *transcriptCache) position(key string) int {
	if key != "" && c != nil {
		for i, r := range c.rows {
			if entryKey(c.entries[r.index]) == key {
				return i
			}
		}
	}
	return -1
}

func (a *app) selectRow(i int) {
	c := a.transcript()
	if c == nil || len(c.rows) == 0 {
		return
	}
	r := c.rows[max(0, min(i, len(c.rows)-1))]
	a.chrome.cursor = entryKey(c.entries[r.index])
	v := a.view(a.selected)
	v.Hold = true
	top, _ := a.chat.GetScrollOffset()
	_, _, _, h := a.chat.GetInnerRect()
	if r.start < top || r.start+r.height > top+h {
		top = max(0, r.start-max(0, h-r.height)/2)
	}
	a.chat.ScrollTo(top, 0)
	a.ui.SetFocus(a.chat)
	a.render()
}

func (a *app) live() {
	a.chrome.cursor = ""
	a.view(a.selected).Hold = false
	a.ui.SetFocus(a.input)
	a.render()
}

// followAtEnd resumes live chat if a view scrolled to row shows the last line,
// and reports whether it does. Every way of scrolling checks it, so reaching the
// bottom works like Back to live.
func (a *app) followAtEnd(row int) bool {
	if a.selected.n == nil {
		return false
	}
	_, _, w, h := a.chat.GetInnerRect()
	if w <= 0 || h <= 0 {
		return false
	}
	// The text view counts lines as if they never wrapped unless its size is
	// set, and would then draw them that way too.
	a.chat.SetSize(0, w)
	lines := a.chat.GetWrappedLineCount()
	a.chat.SetSize(0, 0)
	if max(0, row)+h < lines {
		return false
	}
	v := a.view(a.selected)
	if !v.Hold {
		return true
	}
	v.Hold = false
	a.chrome.cursor = ""
	// Selecting a message in Classic moves the focus to the chat. Hand it back
	// so typing goes to the message box again.
	if a.classic() && a.ui.GetFocus() == a.chat {
		a.ui.SetFocus(a.input)
	}
	a.chat.ScrollToEnd()
	a.render()
	return true
}

// selectNext moves the selection down a message. Past the last one it returns
// to live chat.
func (a *app) selectNext(i int) {
	if i+1 >= len(a.chatCache.rows) {
		a.live()
		return
	}
	a.selectRow(i + 1)
}

func (a *app) clickRow(x, y int) bool {
	if isHelp(a.selected) {
		return a.helpClick(y)
	}
	c := a.transcript()
	if c == nil {
		return false
	}
	top, _ := a.chat.GetScrollOffset()
	for i, r := range c.rows {
		if top+y < r.start || top+y >= r.start+r.height {
			continue
		}
		if top+y == r.start && r.end == r.index+1 {
			if x <= len(a.clockFormat()) {
				a.toggleSaved(i)
				if a.chrome.cursor == "" {
					a.ui.SetFocus(a.input)
				}
				return true
			}
			if x > len(a.clockFormat()) && x <= len(a.clockFormat())+c.nickWidth {
				if nick := splitEntry(c.entries[r.index]).Nick; nick != "" {
					a.showPanel(panelNick, nick)
					return true
				}
			}
		}
		if r.burst != "" {
			v := a.view(a.selected)
			if v.expanded == nil {
				v.expanded = map[string]bool{}
			}
			if v.expanded[r.burst] {
				delete(v.expanded, r.burst)
			} else {
				v.expanded[r.burst] = true
			}
			a.chatCache = nil
			a.render()
			if a.chrome.cursor == "" {
				a.ui.SetFocus(a.input)
			}
		} else {
			a.selectRow(i)
		}
		return true
	}
	return false
}

func (a *app) quote() {
	c := a.transcript()
	i := c.position(a.chrome.cursor)
	if i < 0 {
		return
	}
	r := c.rows[i]
	p := splitEntry(c.entries[r.index])
	text := strings.TrimSpace(clean(appearance.Plain(p.Nick + " " + p.Body)))
	a.input.SetText("> " + text + " " + a.input.GetText())
	a.live()
}

func (a *app) classicKey(e *tcell.EventKey) bool {
	if a.panelKey(e) {
		return true
	}
	if a.chatSelection != nil {
		return false
	}
	action := a.keys.Match(terminalStroke(e))
	if action == "find" {
		a.findPicker("")
		return true
	}
	c := a.transcript()
	if c == nil || len(c.rows) == 0 {
		return false
	}
	i := c.position(a.chrome.cursor)
	if e.Key() == tcell.KeyPgUp || e.Key() == tcell.KeyPgDn && i >= 0 {
		_, _, _, h := a.chat.GetInnerRect()
		top, _ := a.chat.GetScrollOffset()
		target := top
		if i >= 0 {
			target = c.rows[i].start
		}
		if e.Key() == tcell.KeyPgUp {
			target -= max(1, h-1)
		} else {
			target += max(1, h-1)
		}
		for j, r := range c.rows {
			if r.start+r.height > target {
				a.selectRow(j)
				if j == 0 && e.Key() == tcell.KeyPgUp {
					a.remoteScrollTop()
				}
				return true
			}
		}
		a.live()
		return true
	}
	if i < 0 {
		if e.Key() == tcell.KeyEscape && a.view(a.selected).Hold {
			a.live()
			return true
		}
		return false
	}
	if e.Key() == tcell.KeyEscape || e.Key() == tcell.KeyEnd && e.Modifiers()&tcell.ModCtrl != 0 {
		a.live()
		return true
	}
	if a.ui.GetFocus() != a.chat || action != "" {
		return false
	}
	switch e.Key() {
	case tcell.KeyUp:
		a.selectRow(i - 1)
		if i <= 1 {
			a.remoteScrollTop()
		}
	case tcell.KeyDown:
		a.selectNext(i)
	case tcell.KeyRune:
		switch e.Rune() {
		case 'j':
			a.selectNext(i)
		case 'k':
			a.selectRow(i - 1)
		case 'g':
			a.selectRow(0)
		case 'G':
			a.live()
		case 's':
			a.toggleSaved(i)
		case 'q':
			a.quote()
		case '/':
			a.findPicker("")
		default:
			return false
		}
	default:
		return false
	}
	return true
}

func (a *app) drawCursor(screen tcell.Screen, f chatFrame) {
	c := a.transcript()
	i := c.position(a.chrome.cursor)
	if i < 0 {
		return
	}
	r := c.rows[i]
	top, _ := a.chat.GetScrollOffset()
	for y := max(0, r.start-top); y < min(f.h, r.start+r.height-top); y++ {
		for x := 0; x < f.w; {
			ch, comb, style, w := screen.GetContent(f.x+x, f.y+y)
			screen.SetContent(f.x+x, f.y+y, ch, comb, style.Background(tc(a.palette.Selection)))
			x += max(1, w)
		}
	}
}

func (a *app) scrollActions(i int) string {
	text := fmt.Sprintf("Scroll %d/%d", i+1, len(a.chatCache.rows))
	if a.narrow(44) {
		text = fmt.Sprintf("%d/%d", i+1, len(a.chatCache.rows))
	}
	save := "Save"
	if slices.Contains(a.chrome.saved, a.savedRef(i)) {
		save = "Unsave"
	}
	if r := a.chatCache.rows[i]; r.end > r.index+1 {
		save = "Expand"
	}
	for _, item := range []struct {
		label string
		run   func()
	}{
		{"↑", func() { a.selectRow(i - 1) }}, {"↓", func() { a.selectNext(i) }}, {save, func() { a.toggleSaved(i) }}, {"Quote", a.quote}, {"Live", a.live},
	} {
		text += " "
		a.addHit(cellWidth(text), item.label, item.run)
		text += item.label
	}
	return text
}

// Bar hit ranges are measured in terminal cells relative to the right-hand text.
type barHit struct {
	start, end int
	run        func()
}

func (a *app) addHit(start int, label string, run func()) {
	a.chrome.hits = append(a.chrome.hits, barHit{start, start + cellWidth(label), run})
}

func (a *app) classicClick(x, y int) bool {
	if a.panelClick(x, y) {
		return true
	}
	c := &a.chrome
	l, t, w, _ := c.info.GetRect()
	if y == t && x >= l && x < l+w {
		for _, hit := range c.hits {
			if x >= hit.start && x < hit.end {
				hit.run()
				return true
			}
		}
		if !a.visual.DisableStatusSwitcher {
			a.switcher()
		}
		return true
	}
	if !a.studio.open && a.splitSelection.n != nil && c.splitTopic.InRect(x, y) {
		left, _, width, _ := c.splitTopic.GetRect()
		controls := a.splitControls(width)
		offset := x - (left + width - 1 - cellWidth(controls))
		switch {
		case controls != "" && offset >= cellWidth(controls)-1:
			a.splitCommand("/unsplit")
		case strings.HasPrefix(controls, "Change") && offset >= 0 && offset < len("Change"):
			a.bufferLayoutDialog()
		default:
			a.focusSplit()
		}
		return true
	}
	l, t, w, _ = c.topic.GetRect()
	if y == t && x >= l && x < l+w {
		if toggle := a.nickToggle(w); toggle != "" && x >= l+w-1-cellWidth(toggle) {
			return false
		}
		if c.findX > 0 && x >= c.findX && x < c.findX+4 {
			a.findPicker("")
		} else {
			a.switcher()
		}
		return true
	}
	if a.nicksVisible() && a.channelSelected() && a.nicks.InRect(x, y) {
		_, top, _, _ := a.nicks.GetInnerRect()
		offset, _ := a.nicks.GetScrollOffset()
		i := y - top + offset
		if i >= 0 && i < len(c.names) {
			a.showPanel(panelNick, c.names[i])
			return true
		}
	}
	return false
}
