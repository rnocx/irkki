package tui

import (
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func (a *app) fsetMouse(e *tcell.EventMouse, action tview.MouseAction, x, y int) bool {
	if e == nil || a.selected.n == nil || a.selected.n.profile.Backend != "weechat" || !a.selected.n.profile.WeeChat.StructuredFSet || !isFSetBuffer(a.selected.name) {
		return false
	}
	if action != tview.MouseLeftDown && action != tview.MouseRightDown {
		return false
	}
	f := a.chatFrame
	if x < f.x || x >= f.x+f.w || y < f.y || y >= f.y+f.h {
		return false
	}
	_, top, _, _ := a.chat.GetInnerRect()
	scroll, _ := a.chat.GetScrollOffset()
	index := scroll + y - top - 1 // the table header occupies the first row
	if index < 0 || index >= len(a.fsetRows) {
		return false
	}
	option := a.fsetRows[index]
	if action == tview.MouseRightDown {
		if option.Type != "boolean" {
			a.message("Right-click toggles boolean settings; click other values to edit them")
			return true
		}
		value := "on"
		if strings.EqualFold(option.effectiveValue(), "on") {
			value = "off"
		}
		a.sendFSetCommand(fsetSettingCommand(option, value))
		return true
	}
	a.input.SetText(fsetSettingCommand(option, option.effectiveValue()))
	text := a.input.GetText()
	a.input.Select(len(text), len(text))
	a.ui.SetFocus(a.input)
	return true
}

func (a *app) sendFSetCommand(command string) {
	n := a.selected.n
	if n == nil || n.relay == nil {
		return
	}
	id, generation := n.remote[a.selected.name], n.generation
	go func() {
		err := n.relay.Input(id, command)
		a.post(func() {
			if generation == n.generation && err != nil {
				a.message(err.Error())
			}
		})
	}()
}
