package tui

import (
	"fmt"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/core"
)

// Keyboard buffer switching. Every buffer gets a number in the order the
// buffer list shows it (folding a network does not renumber anything), so
// Alt+3, /go 3 and the optional numbers in the sidebar always agree.

// nodeSelection maps a buffer-list row to the buffer it opens.
func nodeSelection(node *tview.TreeNode) (selection, bool) {
	switch ref := node.GetReference().(type) {
	case selection:
		return ref, true
	case *network:
		return selection{ref, "Server"}, true
	case bufferGroup:
		if name := ref.statusBuffer(); name != "" {
			return selection{ref.network, name}, true
		}
	}
	return selection{}, false
}

// activateTreeNode is shared by keyboard and explicit mouse selection. Keeping
// this path in one place avoids display-only group rows being treated like
// ordinary buffers.
func (a *app) activateTreeNode(node *tview.TreeNode) {
	if node == nil {
		return
	}
	a.tree.SetCurrentNode(node)
	switch ref := node.GetReference().(type) {
	case selection:
		a.selectBuffer(ref)
	case *network:
		a.selectBuffer(selection{ref, "Server"})
	case bufferGroup:
		if name := ref.statusBuffer(); name != "" {
			a.selectBuffer(selection{ref.network, name})
		} else {
			node.SetExpanded(!node.IsExpanded())
			a.render()
		}
	}
}

// treeMouse selects the visible row under the pointer before tview's default
// mouse handling. This is important because the application-level mouse
// capture also handles split panes, resizing, glyphs, and text selection.
func (a *app) treeMouse(e *tcell.EventMouse, action tview.MouseAction) bool {
	if action != tview.MouseLeftDown || !a.buffersVisible() || a.tree == nil {
		return false
	}
	x, y := e.Position()
	left, top, width, height := a.tree.GetInnerRect()
	if a.classic() {
		left, top, width, height = a.tree.GetRect()
	}
	if x < left || x >= left+width || y < top || y >= top+height {
		return false
	}
	rows := a.visibleNodes()
	index := y - top + a.tree.GetScrollOffset()
	if index < 0 || index >= len(rows) {
		return false
	}
	a.activateTreeNode(rows[index])
	return true
}

type numbered struct {
	node *tview.TreeNode
	sel  selection
}

// numberedRows lists the rows of a buffer-list tree that open a buffer, once
// per buffer, in display order.
func numberedRows(root *tview.TreeNode) []numbered {
	var rows []numbered
	if root == nil {
		return rows
	}
	seen := map[selection]bool{}
	root.Walk(func(node, _ *tview.TreeNode) bool {
		if s, ok := nodeSelection(node); ok && !seen[s] {
			seen[s] = true
			rows = append(rows, numbered{node, s})
		}
		return true
	})
	return rows
}

// jumpList is the numbered buffer order.
func (a *app) jumpList() []selection {
	rows := numberedRows(a.tree.GetRoot())
	out := make([]selection, len(rows))
	for i, r := range rows {
		out[i] = r.sel
	}
	return out
}

// numberWidth is the width of the number column: the digits of the highest
// buffer number plus one space. It is zero when numbers are off.
func (a *app) numberWidth() int {
	if !a.visual.ShowNumbers && !a.classic() {
		return 0
	}
	return len(strconv.Itoa(len(numberedRows(a.tree.GetRoot())))) + 1
}

// treeInner reserves the number column at the left edge of the buffer list.
// It is the tree's draw hook, so it returns the inner rectangle the way tview
// would for a bordered box, minus the column.
func (a *app) treeInner(_ tcell.Screen, x, y, width, height int) (int, int, int, int) {
	gutter := a.numberWidth()
	if gutter > width-2 {
		gutter = 0
	}
	if a.classic() {
		return x + gutter, y, width - gutter, height
	}
	return x + 1 + gutter, y + 1, width - 2 - gutter, height - 2
}

// visibleRows lists the rows tview shows, in order: the children of every
// expanded node, skipping the hidden root.
func visibleRows(node *tview.TreeNode, level int, rows []*tview.TreeNode) []*tview.TreeNode {
	if level >= 1 {
		rows = append(rows, node)
	}
	if node.IsExpanded() {
		for _, child := range node.GetChildren() {
			rows = visibleRows(child, level+1, rows)
		}
	}
	return rows
}

// drawBufferNumbers paints each buffer's number in the column treeInner
// reserved. It runs after the tree has drawn, so it sees the final scroll
// position.
func (a *app) drawBufferNumbers(screen tcell.Screen) {
	if !a.pages.HasPage("dialog") {
		a.paintBufferNumbers(screen)
	}
}

func (a *app) paintBufferNumbers(screen tcell.Screen) {
	gutter := a.numberWidth()
	root := a.tree.GetRoot()
	if gutter == 0 || root == nil || !a.buffersVisible() {
		return
	}
	inner, top, _, height := a.tree.GetInnerRect()
	column := inner - gutter
	if column < 0 {
		return
	}
	number := map[*tview.TreeNode]int{}
	for i, r := range numberedRows(root) {
		number[r.node] = i + 1
	}
	rows := visibleRows(root, 0, nil)
	offset := a.tree.GetScrollOffset()
	style := a.normalStyle().Foreground(tc(appearance.Readable(a.palette.ANSI[8], a.palette)))
	for i := offset; i < len(rows) && i-offset < height; i++ {
		y := top + i - offset
		if a.classic() {
			a.drawClassicRow(screen, rows[i], y, number[rows[i]], gutter)
			continue
		}

		for x := column; x < inner; x++ {
			screen.SetContent(x, y, ' ', nil, style)
		}
		if n, ok := number[rows[i]]; ok {
			text := strconv.Itoa(n)
			for j, r := range text {
				screen.SetContent(inner-1-len(text)+j, y, r, nil, style)
			}
		}
	}
}

func (a *app) jumpTo(s selection) {
	if s == a.selected {
		return
	}
	a.selectBuffer(s)
	a.reveal(s)
}

func (a *app) jumpNumber(n int) {
	list := a.jumpList()
	if n < 1 || n > len(list) {
		a.message(fmt.Sprintf("No buffer %d (there are %d)", n, len(list)))
		return
	}
	a.jumpTo(list[n-1])
}

// jumpRelative moves to the previous or next buffer, wrapping at the ends.
func (a *app) jumpRelative(delta int) {
	// The row of a remote with nothing to list opens the Irkki window, so
	// stepping onto it would start again from the top.
	list := slices.DeleteFunc(a.jumpList(), func(s selection) bool { return s.n != nil && a.hidden(s.n, s.name) })
	if len(list) == 0 {
		return
	}
	at := -1
	for i, s := range list {
		if s == a.selected {
			at = i
		}
	}
	if at < 0 {
		if delta > 0 {
			at = -1
		} else {
			at = 0
		}
	}
	a.jumpTo(list[((at+delta)%len(list)+len(list))%len(list)])
}

// jumpLast returns to the buffer you were reading before this one.
func (a *app) jumpLast() {
	for _, s := range a.jumpList() {
		if s == a.previous && s != a.selected {
			a.jumpTo(s)
			return
		}
	}
	a.message("No previous buffer")
}

func (a *app) jumpLabel(s selection) string {
	if isMentions(s) {
		return mentionsName
	}
	if isScripts(s) {
		return scriptsName
	}
	if isWindow(s) || isHelp(s) || isConsole(s) {
		return s.name
	}
	return a.place(s)
}

// jumpName jumps to the best fuzzy match for text.
func (a *app) jumpName(text string) {
	list := a.jumpList()
	labels := make([]string, len(list))
	for i, s := range list {
		labels[i] = a.jumpLabel(s)
	}
	hits := core.RankFuzzy(text, labels)
	if len(hits) == 0 {
		a.message("No buffer matches " + text)
		return
	}
	a.jumpTo(list[hits[0]])
}

// escWindow is how long after Esc the next key counts as Alt+key.
const escWindow = time.Second

// escMeta makes Alt shortcuts work on terminals that do not send Alt (macOS
// Terminal.app without "Use Option as Meta key", for one). A terminal sends
// Alt+3 as Esc then 3, so pressing Esc and then 3 within escWindow is treated
// as Alt+3. The key only becomes Alt+key when that is a real shortcut, so
// typing after Esc is otherwise untouched.
func (a *app) escMeta(e *tcell.EventKey) *tcell.EventKey {
	at := a.escAt
	a.escAt = time.Time{}
	if at.IsZero() || time.Since(at) > escWindow || e.Key() != tcell.KeyRune || e.Modifiers()&(tcell.ModAlt|tcell.ModCtrl) != 0 {
		return e
	}
	alt := tcell.NewEventKey(tcell.KeyRune, e.Rune(), e.Modifiers()|tcell.ModAlt)
	if _, ok := altNumber(alt); ok || a.keys.Match(terminalStroke(alt)) != "" {
		return alt
	}
	return e
}

// altNumber reports the buffer number for Alt+1..9 / Option+1..9 (0 is 10).
// On macOS, Cmd+1..9 is also accepted when the terminal forwards Command.
func altNumber(e *tcell.EventKey) (int, bool) {
	mod := e.Modifiers()
	hasAlt := mod&tcell.ModAlt != 0
	hasCmd := runtime.GOOS == "darwin" && mod&tcell.ModMeta != 0
	if e.Key() != tcell.KeyRune || (!hasAlt && !hasCmd) || mod&(tcell.ModCtrl|tcell.ModShift) != 0 {
		return 0, false
	}
	r := e.Rune()
	if r < '0' || r > '9' {
		return 0, false
	}
	if r == '0' {
		return 10, true
	}
	return int(r - '0'), true
}

// jumpCommand handles /go [number|name] and /numbers [on|off].
func (a *app) jumpCommand(text string) bool {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return false
	}
	switch fields[0] {
	case "/go":
		arg := strings.TrimSpace(strings.TrimPrefix(text, "/go"))
		switch {
		case arg == "":
			a.jumpLast()
		default:
			if n, err := strconv.Atoi(arg); err == nil {
				a.jumpNumber(n)
			} else {
				a.jumpName(arg)
			}
		}
		return true
	case "/numbers":
		arg := ""
		if len(fields) > 1 {
			arg = fields[1]
		}
		show, ok := core.ParseToggle(arg, a.visual.ShowNumbers)
		if !ok || len(fields) > 2 {
			a.message("Usage: /numbers [on|off]")
			return true
		}
		a.visual.ShowNumbers = show
		a.saveVisual()
		a.render()
		if show {
			a.message("Buffer numbers shown")
		} else {
			a.message("Buffer numbers hidden")
		}
		return true
	}
	return false
}
