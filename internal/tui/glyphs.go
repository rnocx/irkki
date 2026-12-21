package tui

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// findGlyphs records where the collapse glyphs of the buffer list were drawn,
// so a click on exactly that cell can collapse or expand its row.
func (a *app) findGlyphs(screen tcell.Screen) {
	a.glyphCells = map[[2]int]bool{}
	if !a.buffersVisible() {
		return
	}
	x, y, w, h := a.tree.GetInnerRect()
	for row := y; row < y+h; row++ {
		for col := x; col < x+w; col++ {
			if r, _, _, _ := screen.GetContent(col, row); r == []rune(glyphOpen)[0] || r == []rune(glyphClosed)[0] {
				a.glyphCells[[2]int{col, row}] = true
			}
		}
	}
}

// visibleNodes lists the tree rows in display order (the hidden root excluded).
func (a *app) visibleNodes() []*tview.TreeNode {
	var rows []*tview.TreeNode
	var walk func(*tview.TreeNode)
	walk = func(n *tview.TreeNode) {
		for _, child := range n.GetChildren() {
			rows = append(rows, child)
			if child.IsExpanded() {
				walk(child)
			}
		}
	}
	if root := a.tree.GetRoot(); root != nil {
		walk(root)
	}
	return rows
}

// glyphClick toggles the row whose glyph was pressed and reports whether the
// press was on a glyph (and so must not also select the row).
func (a *app) glyphClick(action tview.MouseAction, x, y int) bool {
	if !a.glyphCells[[2]int{x, y}] {
		return false
	}
	switch action {
	case tview.MouseLeftDown:
		_, top, _, _ := a.tree.GetInnerRect()
		rows := a.visibleNodes()
		if i := y - top + a.tree.GetScrollOffset(); i >= 0 && i < len(rows) {
			rows[i].SetExpanded(!rows[i].IsExpanded())
			a.render()
		}
		return true
	case tview.MouseLeftUp, tview.MouseLeftClick:
		return true
	}
	return false
}
