package tui

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// resizePanel lets the buffer list and user list be resized by dragging the
// border they share with the chat. Hold Ctrl while pressing on the border (a
// plain press on the border column also works, for terminals that do not
// report modifiers on mouse events). It reports whether the event was used.
func (a *app) resizePanel(e *tcell.EventMouse, action tview.MouseAction, x int) bool {
	_, y := e.Position()
	if a.resizeSplit(action, x, y) {
		return true
	}
	switch action {
	case tview.MouseLeftDown:
		a.resizing = -1
		if a.buffersVisible() {
			tx, _, tw, _ := a.tree.GetRect()
			if edge := tx + tw; x == edge-1 || x == edge {
				a.resizing = 0
			}
		}
		if a.resizing < 0 && a.nicksVisible() && a.channelSelected() {
			nx, _, _, _ := a.nicks.GetRect()
			if x == nx-1 || x == nx {
				a.resizing = 1
			}
		}
		if a.resizing < 0 {
			a.resizing = -1
			return false
		}
		// Ctrl is accepted but not required; either way the press starts a drag.
		_ = e.Modifiers()&tcell.ModCtrl != 0
		return true
	case tview.MouseMove:
		if a.resizing < 0 {
			return false
		}
		a.setPanelEdge(a.resizing, x)
		return true
	case tview.MouseLeftUp:
		if a.resizing < 0 {
			return false
		}
		a.setPanelEdge(a.resizing, x)
		a.resizing = -1
		a.saveLayout()
		return true
	}
	return false
}

// resizeSplit lets the secondary chat pane be resized by dragging the divider
// between the two split panes, matching the sidebar resize interaction.
func (a *app) resizeSplit(action tview.MouseAction, x, y int) bool {
	if a.splitSelection.n == nil || a.splitChat == nil {
		return false
	}
	activeX, activeY, activeW, activeH := a.chat.GetRect()
	inactiveX, inactiveY, inactiveW, inactiveH := a.splitChat.GetRect()
	near := false
	if a.splitHorizontal {
		edge := activeY
		near = y == edge-1 || y == edge
	} else {
		edge := activeX
		near = x == edge-1 || x == edge
	}
	switch action {
	case tview.MouseLeftDown:
		if !near {
			return false
		}
		a.resizing = 2
		return true
	case tview.MouseMove:
		if a.resizing != 2 {
			return false
		}
		a.setSplitEdge(x, y, activeX, activeY, activeW, activeH, inactiveX, inactiveY, inactiveW, inactiveH)
		return true
	case tview.MouseLeftUp:
		if a.resizing != 2 {
			return false
		}
		a.setSplitEdge(x, y, activeX, activeY, activeW, activeH, inactiveX, inactiveY, inactiveW, inactiveH)
		a.resizing = -1
		a.saveLayout()
		return true
	}
	return false
}

func (a *app) setSplitEdge(x, y, activeX, activeY, activeW, activeH, inactiveX, inactiveY, inactiveW, inactiveH int) {
	var ratio int
	if a.splitHorizontal {
		start := min(activeY, inactiveY)
		end := max(activeY+activeH, inactiveY+inactiveH)
		total := end - start
		if total <= 0 {
			return
		}
		ratio = (activeY + activeH - y) * 100 / total
	} else {
		start := min(activeX, inactiveX)
		end := max(activeX+activeW, inactiveX+inactiveW)
		total := end - start
		if total <= 0 {
			return
		}
		ratio = (activeX + activeW - x) * 100 / total
	}
	ratio = max(20, min(80, ratio))
	if !a.visual.SplitActivePane && !a.splitActive {
		ratio = 100 - ratio
	}
	if ratio != a.splitRatio {
		a.splitRatio = ratio
		a.relayout()
	}
}

// setPanelEdge moves a panel border to column x, within the allowed widths.
func (a *app) setPanelEdge(which, x int) {
	var width int
	if which == 0 {
		tx, _, _, _ := a.tree.GetRect()
		width = x - tx + 1
	} else {
		nx, _, nw, _ := a.nicks.GetRect()
		width = nx + nw - x
	}
	width = max(10, min(60, width))
	if a.widths[which] == width {
		return
	}
	a.widths[which] = width
	a.relayout()
}
