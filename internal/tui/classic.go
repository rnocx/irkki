package tui

import (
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
	a.visual.ClassicLayout = on
	a.relayout()
	a.updatePrompt()
}

// classicChrome holds the pieces that replace pane borders: thin separators
// and one-row title bars. They are created once and reused by every relayout.
type classicChrome struct {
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
				items = append(items, activityItem{i + 1, true})
			}
			continue
		}
		b := s.n.state.Buffer(s.name)
		if a.badgeShown(s.n, b) {
			items = append(items, activityItem{i + 1, b.Highlights > 0})
		}
	}
	return items
}

// infoLine is the text of the classic status bar: the time, who you are, the
// buffer you are in and which others have activity. Highlighted buffers come
// last and are marked, so they stand out even without colour.
func (a *app) infoLine(styled bool) string {
	nick := ""
	where := "-"
	number := 0
	if n := a.selected.n; n != nil {
		nick = n.ownNick(a.selected.name)
		if nick == "" {
			nick = n.profile.Nick
		}
		if isMentions(a.selected) {
			where = mentionsName
		} else {
			where = n.displayName() + "/" + n.bufferLabel(a.selected.name)
			if a.selected.name == "Server" {
				where = n.displayName()
			}
		}
		for i, s := range a.jumpList() {
			if s == a.selected {
				number = i + 1
			}
		}
	}
	if nick == "" {
		nick = "offline"
	}
	bracket := func(text string) string { return "[" + clean(text) + "]" }
	if number > 0 {
		where = strconv.Itoa(number) + ":" + where
	}
	parts := []string{"[" + a.clock().Format("15:04") + "]", bracket(nick), bracket(where)}
	text := strings.Join(parts, " ")
	activity := a.activity()
	if styled {
		text = tview.Escape(text)
	}
	if len(activity) == 0 {
		return text
	}
	// Buffers are listed by number. Highlighted ones carry a "!" and, where
	// colour is available, stand out in the theme's alert colour.
	alert := "[" + tc(appearance.Readable(a.palette.ANSI[1], a.palette)).String() + "::b]"
	normal := "[" + tc(a.palette.Foreground).String() + "::BUILDSR]"
	shown := make([]string, 0, len(activity))
	for _, item := range activity {
		label := strconv.Itoa(item.number)
		if item.highlight {
			label += "!"
			if styled {
				label = alert + label + normal
			}
		}
		shown = append(shown, label)
	}
	open := "[Act: "
	if styled {
		open = tview.Escape(open)
	}
	return text + " " + open + strings.Join(shown, ",") + "]"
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
		c.info = a.newTitleBar(func() string { return a.infoLine(true) }, a.statusFollow)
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
		for col := x; col < x+w; col++ {
			screen.SetContent(col, y, ' ', nil, style)
		}
		avail := max(0, w-2)
		left := strings.TrimSpace(title())
		leftW := tview.TaggedStringWidth(left)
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
	return tview.NewFlex().SetDirection(tview.FlexRow).AddItem(bar, 1, 0, false).AddItem(chat, 0, 1, false)
}

// classicLayout arranges the panes with thin separators instead of borders.
func (a *app) classicLayout() {
	c := a.classicParts()
	if a.showBuffers {
		a.layout.AddItem(a.tree, a.widths[0], 0, false).AddItem(c.sepTree, 1, 0, false)
	}
	if a.splitSelection.n != nil {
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
	if a.showNicks && a.channelSelected() {
		a.layout.AddItem(c.sepNicks, 1, 0, false).AddItem(a.nicks, a.widths[1], 0, false)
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
