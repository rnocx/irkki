package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/rnocx/irkki/internal/appearance"
)

// classic reports whether the WeeChat/irssi-style layout is on.
func (a *app) classic() bool { return a.visual.ClassicLayout }

// setClassic switches the layout at runtime. Everything that depends on it is
// rebuilt here, so toggling never needs a restart.
func (a *app) setClassic(on bool) {
	a.chrome.cursor = ""
	a.chrome.panel.kind = panelClosed
	if !on && a.studio.open {
		a.hideStudio()
	}
	a.visual.ClassicLayout = on
	a.relayout()
	a.applyVisual()
}

// classicChrome holds the pieces that replace pane borders: thin separators
// and one-row title bars. They are created once and reused by every relayout.
type classicChrome struct {
	panel                       classicPanel
	saved                       []lineRef
	memberCount, columns, findX int
	revealBuffers, revealNicks  bool
	names                       []string
	hits                        []barHit
	cursor                      string
	visited                     uint64
	sepTree, sepNicks, sepSplit *tview.Box
	topic, splitTopic           *tview.Box
	info                        *tview.Box
}

// applyBorders draws pane borders in the normal layout and removes them in the
// classic one. The chat title is then shown in a bar above the pane instead.
func (a *app) applyBorders() {
	border := !a.classic()
	for _, b := range []*tview.Box{a.tree.Box, a.chat.Box, a.nicks.Box} {
		b.SetBorder(border)
	}
	if a.splitChat != nil {
		a.splitChat.Box.SetBorder(border)
	}
	a.nicks.SetWrap(border)
	a.tree.SetGraphics(border)
	a.input.Box.SetBorder(border)
}

// clock is the time shown in the infobar; tests replace it.
func (a *app) clock() time.Time {
	if a.now != nil {
		return a.now()
	}
	return time.Now()
}

// buildRoot stacks the panes over the bars and the input. The normal layout
// has a message line over a boxed input; the classic one has an infobar and an
// unboxed input. It runs on every relayout, so the toggle works at runtime.
func (a *app) buildRoot() {
	if a.root == nil {
		return
	}
	a.root.Clear()
	if a.connectionBannerRows > 0 {
		a.root.AddItem(a.connectionBanner, a.connectionBannerRows, 0, false)
	}
	a.root.AddItem(a.layout, 0, 1, false)
	if a.classic() {
		a.root.AddItem(a.classicParts().info, 1, 0, false).AddItem(a.composerRow, 1, 0, true)
		return
	}
	a.root.AddItem(a.status, 1, 0, false).AddItem(a.composerRow, 3, 0, true)
}

// activityItem is one buffer with something unread, as the infobar lists it.
type activityItem struct {
	target    selection
	number    int
	highlight bool
}

// activity lists the buffers other than the open one that hold unread lines,
// by the number the buffer list and /go use.
func (a *app) activity() []activityItem {
	var items []activityItem
	for i, s := range a.jumpList() {
		if s == a.selected {
			continue
		}
		if isMentions(s) {
			if n := a.unreadMentions(); n > 0 && a.mentionsWindowFor() {
				items = append(items, activityItem{target: s, number: i + 1, highlight: true})
			}
			continue
		}
		b := s.n.state.Buffer(s.name)
		if a.badgeShown(s.n, b) {
			items = append(items, activityItem{target: s, number: i + 1, highlight: b.Highlights > 0})
		}
	}
	return items
}

// Show the first highlighted destination by name. Mentions aggregates the
// same traffic, so it only needs a slot if no source buffer is visible.
func (a *app) activityText() string {
	items := a.activity()
	if len(items) == 0 {
		return ""
	}
	hasSourceHighlight := false
	for _, item := range items {
		if item.highlight && !isMentions(item.target) {
			hasSourceHighlight = true
			break
		}
	}
	offset := 5
	var labels []string
	for _, highlight := range []bool{true, false} {
		for _, item := range items {
			if item.highlight != highlight {
				continue
			}
			sel := item.target
			if isMentions(sel) && hasSourceHighlight {
				continue
			}
			label := strconv.Itoa(item.number)
			if highlight {
				label += "!"
			}
			if len(labels) == 0 && !a.narrow(60) {
				label += " " + clean(sel.n.bufferLabel(sel.name))
			}
			label = tview.Escape(label)
			if highlight {
				label = "[" + a.rankColor(1).String() + "::b]" + label + "[-::B]"
			}
			a.addHit(offset, label, func() { a.jumpTo(sel) })
			offset += cellWidth(label) + 2
			labels = append(labels, label)
		}
	}
	return "Act: " + strings.Join(labels, "  ")
}

func (a *app) infoLine() string {
	where := "offline"
	if n := a.selected.n; n != nil {
		where = n.displayName()
		if isVirtual(a.selected) {
			where = a.selected.name
		} else if a.selected.name != "Server" {
			where += "/" + n.bufferLabel(a.selected.name)
		}
		for i, s := range a.jumpList() {
			if s == a.selected {
				where = strconv.Itoa(i+1) + " " + where
				break
			}
		}
	}
	return a.statusText(where)
}

func (a *app) toggleNicks() {
	if a.narrow(80) {
		a.chrome.revealNicks = !a.chrome.revealNicks
	} else {
		a.showNicks = !a.showNicks
	}
	a.relayout()
	a.render()
}

func (a *app) nickToggle(width int) string {
	if !a.channelSelected() || width < 24 {
		return ""
	}
	sign := "+"
	if a.nicksVisible() {
		sign = "−"
	}
	return strconv.Itoa(a.chrome.memberCount) + " nicks " + sign
}

// networkStyle marks a network's own row in the flat buffer list, where there
// is no tree structure left to show which rows belong to which network.
func (a *app) networkStyle(selected bool) tcell.Style {
	style := a.normalStyle()
	if selected {
		style = a.selectedStyle()
	}
	return style.Foreground(a.accentColor()).Bold(true)
}

// flattenTree turns the network tree into the flat, numbered list the classic
// layout shows: every row becomes a direct child of the root, in the order the
// tree had, so numbering and jumping are unchanged. Collapse glyphs go too,
// since nothing can be folded any more.
func flattenTree(root *tview.TreeNode) {
	var rows []*tview.TreeNode
	var walk func(*tview.TreeNode)
	walk = func(node *tview.TreeNode) {
		for _, child := range node.GetChildren() {
			rows = append(rows, child)
			walk(child)
		}
	}
	walk(root)
	root.ClearChildren()
	for _, row := range rows {
		row.ClearChildren()
		row.SetExpanded(true)
		text := row.GetText()
		for _, glyph := range []string{glyphOpen + " ", glyphClosed + " "} {
			text = strings.TrimPrefix(text, glyph)
		}
		root.AddChild(row.SetText(text))
	}
}

func (a *app) classicParts() *classicChrome {
	c := &a.chrome
	if c.sepTree == nil {
		c.sepTree, c.sepNicks, c.sepSplit = a.newSeparator(), a.newSeparator(), a.newSeparator()
		c.topic = a.newTitleBar(func() string { return a.chat.GetTitle() })
		c.splitTopic = a.newTitleBar(func() string { return a.splitChat.GetTitle() })
		c.info = a.newTitleBar(a.infoLine, a.statusFollow)
	}
	return c
}

func (a *app) dimColor() tcell.Color {
	return tc(appearance.Readable(a.palette.ANSI[8], a.palette))
}

// newSeparator is a one-column rule between two panes.
func (a *app) newSeparator() *tview.Box {
	b := tview.NewBox()
	b.SetDrawFunc(func(screen tcell.Screen, x, y, w, h int) (int, int, int, int) {
		style := tcell.StyleDefault.Foreground(a.dimColor()).Background(a.backgroundColor())
		for row := y; row < y+h; row++ {
			screen.SetContent(x, row, '│', nil, style)
		}
		return x, y, w, h
	})
	return b
}

// newTitleBar is a one-row bar showing a pane's title, which the normal layout
// puts in the pane's border.
//
// An optional follow function supplies text that sits right after the title, so
// it moves with the title instead of waiting at the far edge, where the eye is
// not. The title is cut back to half the width if the two do not fit together.
func (a *app) newTitleBar(title func() string, follow ...func() string) *tview.Box {
	b := tview.NewBox()
	b.SetDrawFunc(func(screen tcell.Screen, x, y, w, h int) (int, int, int, int) {
		style := a.selectedStyle()
		if a.palette.Name == "Irkki" {
			style = style.Background(tcell.NewHexColor(0x203544))
		}
		for col := x; col < x+w; col++ {
			screen.SetContent(col, y, ' ', nil, style)
		}
		avail := max(0, w-2)
		left := strings.TrimSpace(title())
		var right string
		switch b {
		case a.chrome.topic:
			a.chrome.findX = 0
			right = a.nickToggle(w)
			if a.transcript() != nil && cellWidth(right)+6 <= avail/2 && avail >= 16 {
				right = strings.TrimSpace("Find  " + right)
				a.chrome.findX = x + w - 1 - cellWidth(right)
			}
		case a.chrome.splitTopic:
			right = a.splitControls(w)
		case a.chrome.info:
			a.chrome.hits = nil
			if i := a.transcript().position(a.chrome.cursor); i >= 0 {
				right = a.scrollActions(i)
			} else if a.transcript() != nil && a.chatSelection == nil && a.view(a.selected).Hold {
				right = "↓ Back to live"
				a.addHit(0, right, a.live)
			} else if a.field("activity") {
				right = a.activityText()
			}
		}
		if right != "" && avail >= 16 {
			rightW := min(cellWidth(right), avail/2)
			if b == a.chrome.info {
				if a.chrome.cursor != "" || right == "↓ Back to live" {
					rightW = min(cellWidth(right), avail-5)
				}
				for i := range a.chrome.hits {
					hit := &a.chrome.hits[i]
					hit.start += x + w - 1 - rightW
					hit.end = min(x+w-1, hit.end+x+w-1-rightW)
				}
			}
			tview.Print(screen, right, x+w-1-rightW, y, rightW, tview.AlignLeft, a.accentColor())
			avail -= rightW + 1
		}
		leftW := tview.TaggedStringWidth(left)
		if b == a.chrome.info && a.chrome.cursor == "" && avail >= 20 {
			if a.visual.CatchUp || len(a.chrome.saved) > 0 {
				saved := "★ " + strconv.Itoa(len(a.chrome.saved))
				start := x + 1 + avail - cellWidth(saved)
				tview.Print(screen, saved, start, y, cellWidth(saved), tview.AlignLeft, a.rankColor(3))
				a.addHit(start, saved, func() { a.showPanel(panelSaved, "") })
				avail -= cellWidth(saved) + 2
			}
			if a.visual.CatchUp {
				count := 0
				for _, s := range a.jumpList() {
					if a.catchUpIncludes(s) && a.badgeShown(s.n, s.n.state.Buffer(s.name)) {
						count++
					}
				}
				unread := "Catch up " + strconv.Itoa(count)
				if avail < leftW+cellWidth(unread)+2 {
					unread = "New " + strconv.Itoa(count)
				}
				start := x + 1 + avail - cellWidth(unread)
				tview.Print(screen, unread, start, y, cellWidth(unread), tview.AlignLeft, a.rankColor(3))
				a.addHit(start, unread, func() { a.showPanel(panelUnread, "") })
				avail -= cellWidth(unread) + 1
			}
		}
		if b == a.chrome.info && a.chrome.cursor == "" && avail >= leftW+10 {
			if len(a.networks) > 0 && avail >= leftW+24 {
				online := 0
				for _, n := range a.networks {
					if n.status == "connected" {
						online++
					}
				}
				label := fmt.Sprintf("%d/%d online", online, len(a.networks))
				start := x + 1 + avail - len(label)
				tview.Print(screen, label, start, y, len(label), tview.AlignLeft, a.accentColor())
				a.addHit(start, label, a.networkStatus)
				avail -= len(label) + 2
			}
			const layouts = "Layouts"
			start := x + 1 + avail - len(layouts)
			tview.Print(screen, layouts, start, y, len(layouts), tview.AlignLeft, a.accentColor())
			a.addHit(start, layouts, a.bufferLayoutDialog)
			avail -= len(layouts) + 2
		}
		if b == a.chrome.info && a.chrome.cursor == "" && a.scripts != nil {
			avail = a.drawScriptStatus(screen, x, y, avail, leftW)
		}
		var extra string
		if len(follow) > 0 {
			extra = follow[0]()
		}
		if extra != "" {
			const gap = 2
			extraW := tview.TaggedStringWidth(extra)
			if leftW+gap+extraW > avail {
				leftW = min(leftW, avail/2)
				extraW = min(extraW, max(0, avail-leftW-gap))
			}
			tview.Print(screen, extra, x+1+leftW+gap, y, extraW, tview.AlignLeft, tc(a.palette.Foreground))
		}
		tview.Print(screen, left, x+1, y, min(leftW, avail), tview.AlignLeft, tc(a.palette.Foreground))
		return x, y, w, h
	})
	return b
}

// statusFollow is what the classic layout shows after the infobar text in
// place of the status line it no longer has: who is typing, or a recent message.
func (a *app) statusFollow() string {
	switch {
	case a.typingShown:
		return tview.Escape(a.status.GetText(true))
	case !a.statusAt.IsZero() && time.Since(a.statusAt) < 2*messageHold:
		return tview.Escape(a.statusBase)
	}
	return ""
}

// pane stacks a title bar over a chat view.
func (a *app) pane(bar *tview.Box, chat tview.Primitive) *tview.Flex {
	pane := tview.NewFlex().SetDirection(tview.FlexRow).AddItem(bar, 1, 0, false).AddItem(chat, 0, 1, false)
	p := &a.chrome.panel
	if chat == a.chat && p.kind != panelClosed {
		p.box.SetBackgroundColor(a.backgroundColor())
		pane.AddItem(p.box, 2, 0, false)
		pane.SetDrawFunc(func(_ tcell.Screen, x, y, w, h int) (int, int, int, int) {
			height := min(7, max(2, len(p.rows)+1))
			if p.kind == panelNick {
				height = 2
				if w < 37 {
					height = 3
				}
			}
			pane.ResizeItem(p.box, min(height, max(1, h-2)), 0)
			return x, y, w, h
		})
	}
	return pane
}

// classicLayout arranges the panes with thin separators instead of borders.
func (a *app) classicLayout() {
	c := a.classicParts()
	if a.buffersVisible() {
		a.layout.AddItem(a.tree, a.panelWidth(0), 0, false).AddItem(c.sepTree, 1, 0, false)
	}
	if a.studio.open {
		center := tview.NewFlex().SetDirection(tview.FlexRow)
		if !a.studio.big {
			center.AddItem(a.pane(c.topic, a.chat), 0, 46, false)
		}
		center.AddItem(a.studioPane(), 0, 54, false)
		a.layout.AddItem(center, 0, 1, false)
	} else if a.splitSelection.n != nil {
		chats := tview.NewFlex()
		if a.splitHorizontal {
			chats.SetDirection(tview.FlexRow)
		}
		first, second := a.splitRatio, 100-a.splitRatio
		if a.visual.SplitActivePane {
			active, inactive := a.splitRatio, 100-a.splitRatio
			if a.splitActive {
				first, second = active, inactive
			} else {
				first, second = inactive, active
			}
		}
		// Same order as the normal layout: the active pane leads while the
		// primary buffer is active, otherwise the split pane does.
		one, two := a.pane(c.topic, a.chat), a.pane(c.splitTopic, a.splitChat)
		if !a.splitActive {
			one, two = two, one
		}
		chats.AddItem(one, 0, first, false)
		if !a.splitHorizontal {
			chats.AddItem(c.sepSplit, 1, 0, false)
		}
		chats.AddItem(two, 0, second, false)
		a.layout.AddItem(chats, 0, 1, false)
	} else {
		a.layout.AddItem(a.pane(c.topic, a.chat), 0, 1, false)
	}
	if a.nicksVisible() && a.channelSelected() {
		a.layout.AddItem(c.sepNicks, 1, 0, false).AddItem(a.nicks, a.panelWidth(1), 0, false)
	}
}

// viewsResized reports whether a chat view's width differs from the one its
// text was last wrapped to, and remembers the new widths. The classic layout
// wraps text itself to keep a hanging indent, so a width change needs a re-render.
func (a *app) viewsResized() bool {
	if !a.classic() || a.pages.HasPage("dialog") {
		return false
	}
	_, _, w, _ := a.chat.GetInnerRect()
	_, _, sw, _ := a.splitChat.GetInnerRect()
	if a.wrapWidths == [2]int{w, sw} {
		return false
	}
	a.wrapWidths = [2]int{w, sw}
	return true
}

// rewrapIfResized runs after every frame on the event loop. QueueUpdate waits
// for that loop, so the re-render has to be queued from another goroutine.
func (a *app) rewrapIfResized() {
	if a.viewsResized() {
		go a.post(a.render)
	}
}

// Paint the count at the right edge even when a long buffer name is clipped.
func (a *app) drawClassicRow(screen tcell.Screen, node *tview.TreeNode, y, number, gutter int) {
	x, _, width, _ := a.tree.GetRect()
	style := node.GetTextStyle().Background(a.tree.GetBackgroundColor())
	if node == a.tree.GetCurrentNode() {
		style = node.GetSelectedTextStyle()
	}
	fg, _, attrs := style.Decompose()
	for col := x; col < x+width; col++ {
		screen.SetContent(col, y, ' ', nil, style)
	}

	if number > 0 {
		tview.Print(screen, strconv.Itoa(number), x, y, gutter-1, tview.AlignRight, a.dimColor())
	}
	labelWidth := width - gutter
	if sel, ok := node.GetReference().(selection); ok {
		unread, highlights := 0, 0
		if isMentions(sel) {
			unread = a.unreadMentions()
			highlights = unread
		} else if !isVirtual(sel) {
			b := sel.n.state.Buffer(sel.name)
			if a.badgeShown(sel.n, b) {
				unread, highlights = a.badgeCounts(sel.n, b)
			}
		}
		if sel == a.splitSelection && sel != a.selected {
			tview.Print(screen, "▸", x+gutter, y, 1, tview.AlignLeft, a.accentColor())
			gutter++
			labelWidth--
		}
		if sel != a.selected && !isVirtual(sel) {
			if v := sel.n.views[sel.n.state.Roster.Fold(sel.name)]; v != nil && v.Draft != "" {
				labelWidth -= 2
				tview.Print(screen, "✎", x+width-2, y, 1, tview.AlignLeft, a.rankColor(3))
			}
		}
		if unread > 0 {
			badge := strconv.Itoa(unread)
			color := a.rankColor(3)
			if highlights > 0 {
				badge += "!"
				color = a.rankColor(1)
			}
			labelWidth -= len(badge) + 2
			tview.Print(screen, badge, x+gutter+labelWidth+1, y, len(badge), tview.AlignLeft, color)
		}
	}
	if labelWidth > 0 {
		text := node.GetText()
		if attrs&tcell.AttrBold != 0 {
			text = "[::b]" + text
		}
		tview.Print(screen, text, x+gutter, y, labelWidth, tview.AlignLeft, fg)
	}
}

func (a *app) narrow(cols int) bool {
	return a.classic() && a.chrome.columns > 0 && a.chrome.columns < cols
}
func (a *app) buffersVisible() bool {
	if a.narrow(60) {
		return a.chrome.revealBuffers
	}
	return a.showBuffers
}
func (a *app) nicksVisible() bool {
	if a.narrow(80) {
		return a.chrome.revealNicks
	}
	return a.showNicks
}
func (a *app) toggleBuffers() {
	if a.narrow(60) {
		a.chrome.revealBuffers = !a.chrome.revealBuffers
	} else {
		a.showBuffers = !a.showBuffers
	}
}
func (a *app) panelWidth(i int) int {
	w := a.widths[i]
	if a.narrow(100) {
		w = min(w, 16-3*i)
	}
	if a.chrome.columns > 0 {
		w = min(w, max(1, a.chrome.columns/3))
	}
	return w
}

// Refit before Flex measures its children. Temporary reveals never change saved widths or visibility.
func (a *app) fitClassic(_ tcell.Screen, x, y, w, h int) (int, int, int, int) {
	c := &a.chrome
	if c.columns != w {
		c.columns = w
		c.revealBuffers, c.revealNicks = false, false
		if a.classic() {
			a.layout.Clear()
			a.classicLayout()
			a.chatCache = nil
		}
	}
	return x, y, w, h
}
func (a *app) clockFormat() string {
	if clock := a.weeChatClock(); clock != "" {
		return clock
	}
	if a.narrow(100) {
		return "15:04"
	}
	return "15:04:05"
}
