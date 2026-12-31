package tui

import (
	"strconv"

	"github.com/gdamore/tcell/v2"
	"github.com/rnocx/irkki/internal/appearance"
)

type scrollIndicator int

const (
	scrollAtBottom scrollIndicator = iota
	scrollAway
	scrollUnread
	scrollHighlight
)

func scrollIndicatorFor(held bool, unread, highlights int) scrollIndicator {
	if !held {
		return scrollAtBottom
	}
	if highlights > 0 {
		return scrollHighlight
	}
	if unread > 0 {
		return scrollUnread
	}
	return scrollAway
}

func (a *app) updateScrollIndicator() {
	if a.chatTitle != "" {
		a.chat.SetTitle(a.chatTitle)
	}
}

func (a *app) scrollIndicatorDetails() (scrollIndicator, string, tcell.Color, bool) {
	if a.selected.n == nil {
		return scrollAtBottom, "", tcell.ColorDefault, false
	}
	v := a.view(a.selected)
	b := a.selected.n.state.Buffer(a.selected.name)
	unread := b.Unread
	if isConsole(a.selected) {
		unread = a.consoleUnread()
	}
	state := scrollIndicatorFor(v.Hold, unread, b.Highlights)
	if state == scrollAtBottom {
		return state, "", tcell.ColorDefault, false
	}
	label := "↓"
	if state == scrollUnread || state == scrollHighlight {
		label += " " + strconv.Itoa(unread)
	}
	if state == scrollHighlight {
		label += "!"
	}
	color := tc(appearance.Readable(a.palette.ANSI[8], a.palette))
	if state == scrollUnread {
		color = tc(appearance.Readable(a.palette.Foreground, a.palette))
	}
	if state == scrollHighlight {
		color = tc(appearance.Readable(a.palette.ANSI[1], a.palette))
	}
	return state, label, color, true
}

func (a *app) scrollIndicatorRect() (int, int, int, int, bool) {
	_, label, _, ok := a.scrollIndicatorDetails()
	if !ok {
		return 0, 0, 0, 0, false
	}
	x, y, w, h := a.chat.GetInnerRect()
	label = " " + label + " "
	if w < len([]rune(label))+1 || h < 1 {
		return 0, 0, 0, 0, false
	}
	return x + w - len([]rune(label)) - 1, y + h - 1, len([]rune(label)), 1, true
}

func (a *app) drawScrollIndicator(screen tcell.Screen) {
	_, label, color, ok := a.scrollIndicatorDetails()
	if !ok || a.pages.HasPage("dialog") || a.studio.open && a.studio.big {
		return
	}
	x, y, w, _, ok := a.scrollIndicatorRect()
	if !ok {
		return
	}
	style := tcell.StyleDefault.Foreground(color).Background(a.backgroundColor()).Bold(true)
	runes := []rune(" " + label + " ")
	for i := 0; i < w && i < len(runes); i++ {
		screen.SetContent(x+i, y, runes[i], nil, style)
	}
}

func (a *app) scrollIndicatorClicked(x, y int) bool {
	rx, ry, rw, rh, ok := a.scrollIndicatorRect()
	return ok && x >= rx && x < rx+rw && y >= ry && y < ry+rh
}
