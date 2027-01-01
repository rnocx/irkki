//go:build cgo && !ci

package gioui

import (
	"fmt"
	"image"
	"image/color"
	"sort"
	"strconv"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/openurl"
)

// chatSize is the transcript font size in sp. The interface scale (scale.go)
// turns it into the configured size.
const chatSize = float32(defaultTextSize)

// layoutRoot draws the three panes and any overlay on top.
func (a *App) layoutRoot(gtx layout.Context) layout.Dimensions {
	fill(gtx, a.col.Bg, gtx.Constraints.Max)
	a.ctxTaken = false
	a.trackMouse(gtx)
	showNicks := a.onHelp() || a.showNicks && a.sel.net != nil && isChannel(a.sel.name)
	if a.sideW == 0 {
		a.sideW, a.nickW = defaultSidebar, defaultNicks
	}
	winW := gtx.Constraints.Max.X
	main := func(gtx layout.Context) layout.Dimensions {
		total := float32(gtx.Constraints.Max.X) / gtx.Metric.PxPerDp
		lw, rw := panelWidths(total, a.sideW, a.nickW, a.showBuffers, showNicks)
		if a.showBuffers && lw < a.sideW {
			lw, rw = fitSidebar(total, lw, rw, a.sideW, a.sidebarNeed(gtx), showNicks)
		}
		return layout.Flex{}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !a.showBuffers {
					return layout.Dimensions{}
				}
				d := a.layoutSidebar(gtx, int(lw*gtx.Metric.PxPerDp+.5))
				// The divider changes the asked-for width; what is drawn is the
				// clamped one, so a narrow window never rewrites the saved size.
				st := op.Offset(image.Pt(d.Size.X, 0)).Push(gtx.Ops)
				dd, done := a.layoutDivider(gtx, &a.sideDiv, &a.sideW, d.Size.X, 1, defaultSidebar)
				st.Pop()
				if done {
					a.savePanels()
				}
				return layout.Dimensions{Size: image.Pt(d.Size.X+dd.Size.X, d.Size.Y)}
			}),
			layout.Flexed(1, a.layoutCenter),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !showNicks {
					return layout.Dimensions{}
				}
				dpx := gtx.Dp(dividerDp)
				origin := winW - int(rw*gtx.Metric.PxPerDp+.5) - dpx
				dd, done := a.layoutDivider(gtx, &a.nickDiv, &a.nickW, origin, -1, defaultNicks)
				if done {
					a.savePanels()
				}
				st := op.Offset(image.Pt(dd.Size.X, 0)).Push(gtx.Ops)
				nd := a.layoutNicklist(gtx, int(rw*gtx.Metric.PxPerDp+.5))
				st.Pop()
				return layout.Dimensions{Size: image.Pt(dd.Size.X+nd.Size.X, nd.Size.Y)}
			}),
		)
	}
	a.stops = a.stops[:0]
	clear(a.stopAt)
	mgtx := gtx
	if a.overlayOpen() {
		// Nothing under an overlay may take keys or clicks.
		mgtx = gtx.Disabled()
	}
	dims := main(mgtx)
	switch {
	case a.prompt != nil:
		a.layoutPrompt(gtx)
	case a.menu != nil:
		a.layoutMenu(gtx)
	case a.browser.open:
		a.layoutBrowser(gtx)
	case a.netstat.open:
		a.layoutNetstatus(gtx)
	case a.dlg != nil:
		a.layoutDialog(gtx)
	case a.scripts.ui.open:
		a.layoutScripts(gtx)
	case a.settings.open:
		a.layoutSettings(gtx)
	case a.search.open:
		a.layoutSearch(gtx)
	case a.notice != nil:
		a.layoutNotice(gtx)
	case a.connect.open:
		a.layoutConnect(gtx)
	case a.switcher.open:
		a.layoutSwitcher(gtx)
	}
	a.endStops(gtx)
	a.layoutTooltip(gtx)
	a.pruneHovered()
	a.hookMouse(gtx)
	return dims
}

// ---- sidebar --------------------------------------------------------------

type sbRow struct {
	loose            bool // a host window listed with no network row above it
	console          bool
	net              *network
	name, key        string
	notify           string
	header, mentions bool   // mentions: the global Mentions entry
	catchup          bool   // the Catch up entry
	saved            bool   // the Saved entry
	help             bool   // the Help entry
	empty            bool   // the hint shown when no network is connected
	window           string // a script window: its key
	unread, hl       int
	pos, count       int // a buffer's place among its network's listed buffers, Server not counted
	num              int // its number for /go, or 0 with numbers off
}

func (a *App) sidebarRows() []sbRow {
	var rows []sbRow
	if !a.hideRows.irkki {
		rows = append(rows, sbRow{key: consoleView, mentions: true, console: true, unread: a.consoleUnread()})
	}
	if !a.hideRows.mentions {
		rows = append(rows, sbRow{key: "mentions", mentions: true, hl: a.totalMentions()})
	}
	if a.catchUp.enabled && !a.hideRows.catchup {
		rows = append(rows, sbRow{key: "catchup", mentions: true, catchup: true, unread: a.catchCount()})
	}
	if !a.hideRows.saved {
		rows = append(rows, sbRow{key: "saved", mentions: true, saved: true})
	}
	if !a.hideRows.scripts {
		for _, w := range a.scripts.windows {
			rows = append(rows, sbRow{key: windowPrefix + w.key, mentions: true, window: w.key})
		}
	}
	if a.helpPane.open {
		rows = append(rows, sbRow{key: "help", mentions: true, help: true})
	}
	if len(a.listedNetworks()) == 0 {
		rows = append(rows, sbRow{key: "empty", empty: true})
	}
	open := a.tabOpen()
	numbers := a.bufferNumbers()
	for _, n := range a.sidebarNetworks() {
		if !a.sidebarTabs && a.nested(n) && a.netOf(n.Parent).collapsed {
			continue
		}
		if a.rowless(n) {
			for _, name := range n.Buffers() {
				if a.hiddenRow(n, name) || name == "Server" {
					continue
				}
				unread, hl := bufferCounts(n.State.Buffer(name))
				if n.Muted(name) {
					unread = 0
				}
				rows = append(rows, sbRow{net: n, name: name, loose: true, key: "buf:" + n.ID + "\x00" + n.State.Roster.Fold(name), unread: unread, hl: hl, num: numbers[numberKey(n, name)]})
			}
			continue
		}
		unread, hl := bufferCounts(n.State.Buffer("Server"))
		if n.Muted("Server") || a.flat(n) {
			unread = 0
		}
		rows = append(rows, sbRow{net: n, name: "Server", key: "net:" + n.ID, header: true, unread: unread, hl: hl, num: numbers[numberKey(n, "Server")]})
		if a.sidebarTabs && n != open || !a.sidebarTabs && n.collapsed {
			continue
		}
		names := n.Buffers()
		for i, name := range names {
			if name == "Server" || a.merged() && n.IsHostWindow(name) {
				continue
			}
			b := n.State.Buffer(name)
			unread, hl := bufferCounts(b)
			if n.Muted(name) {
				unread = 0 // a muted buffer shows mentions only
			}
			rows = append(rows, sbRow{net: n, name: name, notify: n.WeeChatMetadata(name).Notify, key: "buf:" + n.ID + "\x00" + n.State.Roster.Fold(name), unread: unread, hl: hl, pos: i - 1, count: len(names) - 1, num: numbers[numberKey(n, name)]})
		}
	}
	return rows
}

// tabOpen is the network whose buffers the tabbed sidebar lists: the one
// being viewed, else the last one viewed, else the first listed.
func (a *App) tabOpen() *network {
	if a.sel.net != nil && a.sel.net.Listed() && !a.rowless(a.sel.net) {
		a.tabNet = a.sel.net
	}
	if a.tabNet != nil && a.tabNet.Listed() && !a.rowless(a.tabNet) {
		return a.tabNet
	}
	for _, n := range a.sidebarNetworks() {
		if !a.rowless(n) {
			return n
		}
	}
	return nil
}

// sidebarNetworks lists top-level networks, each followed by the networks
// that hang off it (bouncer upstreams, relay servers).
func (a *App) sidebarNetworks() []*network {
	var out []*network
	for _, n := range a.listedNetworks() {
		if n.Parent == nil {
			out = append(out, n)
			for _, c := range a.listedNetworks() {
				if c.Parent == n.Network {
					out = append(out, c)
				}
			}
		}
	}
	return out
}

func (a *App) layoutSidebar(gtx layout.Context, w int) layout.Dimensions {
	gtx.Constraints = layout.Exact(image.Pt(w, gtx.Constraints.Max.Y))
	fill(gtx, a.col.Panel, gtx.Constraints.Max)
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return inset(16, 14, 10, 8, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return a.bold(13, a.col.Muted, "Networks").Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						d := a.clickable(gtx, &a.plus, 8, func(gtx layout.Context) layout.Dimensions {
							return inset(8, 0, 8, 0, a.bold(18, a.col.Muted, "+").Layout)(gtx)
						})
						a.tooltip(gtx, &a.plus, a.plus.Hovered(), "Connections")
						return d
					}),
				)
			})(gtx)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			rows := a.sidebarRows()
			a.sidebar.Axis = layout.Vertical
			return inset(6, 0, 6, 0, func(gtx layout.Context) layout.Dimensions {
				return material.List(a.th, &a.sidebar).Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
					return a.layoutSidebarRow(gtx, rows[i])
				})
			})(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.layoutSidebarFooter(gtx)
		}),
	)
	// right border
	defer clip.Rect{Min: image.Pt(w-1, 0), Max: image.Pt(w, gtx.Constraints.Max.Y)}.Push(gtx.Ops).Pop()
	fill(gtx, a.col.Border, image.Pt(w, gtx.Constraints.Max.Y))
	return layout.Dimensions{Size: image.Pt(w, gtx.Constraints.Max.Y)}
}

func (a *App) layoutSidebarFooter(gtx layout.Context) layout.Dimensions {
	status := "not connected"
	if a.onConsole() {
		status = a.consoleStatus()
	} else if n := a.statusNetwork(); n != nil {
		status = n.StatusText()
	}
	if a.flash != "" {
		if time.Since(a.flashAt) < 6*time.Second {
			status = a.flash
			gtx.Execute(op.InvalidateCmd{At: a.flashAt.Add(6 * time.Second)})
		} else {
			a.flash = ""
		}
	}
	if a.cog.Clicked(gtx) {
		a.openSettingsMenu()
	}
	target := a.statusNetwork()
	if a.disconnectBtn.Clicked(gtx) && target != nil {
		a.disconnect(target)
		a.wantFocus = true
	}
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return hline(gtx, a.col.Border) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if a.scripts.status == "" {
				return layout.Dimensions{}
			}
			return inset(16, 8, 12, 0, oneLine(a.sans(12, a.col.Accent, a.scripts.status)).Layout)(gtx)
		}),
		layout.Rigid(inset(16, 6, 8, 8, func(gtx layout.Context) layout.Dimensions {
			// The buttons are measured first, so a long status is cut short
			// and never pushes them off a narrow sidebar.
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, inset(0, 0, 6, 0, oneLine(a.sans(12, a.col.Fg, status)).Layout)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.footerButton(gtx, &a.disconnectBtn, disconnectIcon, disconnectLabel(target), target != nil)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.footerButton(gtx, &a.cog, settingsIcon, "Settings", true)
				}),
			)
		})),
	)
	a.footerH = dims.Size.Y
	return dims
}

// statusNetwork is the network the footer talks about: the current one.
func (a *App) statusNetwork() *network {
	if a.sel.net != nil {
		return a.sel.net
	}
	if a.onConsole() {
		return nil
	}
	if l := a.listedNetworks(); len(l) > 0 {
		return l[0]
	}
	return nil
}

func (a *App) layoutSidebarRow(gtx layout.Context, r sbRow) layout.Dimensions {
	if r.empty {
		return inset(10, 10, 8, 4, a.sans(12, a.col.Muted, "No connected networks. Press Ctrl+N to connect a saved one.").Layout)(gtx)
	}
	btn := a.click(r.key)
	selected := false
	switch {
	case r.console:
		selected = a.onConsole()
	case r.catchup:
		selected = a.sel.net == nil && a.sel.name == catchupView
	case r.saved:
		selected = a.sel.net == nil && a.sel.name == savedView
	case r.help:
		selected = a.onHelp()
	case r.window != "":
		selected = a.sel.net == nil && a.sel.name == windowPrefix+r.window
	case r.mentions:
		selected = a.sel.net == nil && !isPane(a.sel.name)
	default:
		selected = a.sel.net == r.net && r.net.State.Roster.Same(r.name, a.sel.name)
	}
	if btn.Clicked(gtx) {
		switch {
		case r.console:
			a.selectBuffer(nil, consoleView)
		case r.catchup:
			a.selectBuffer(nil, catchupView)
		case r.saved:
			a.selectBuffer(nil, savedView)
		case r.help:
			a.selectBuffer(nil, helpView)
		case r.window != "":
			a.selectBuffer(nil, windowPrefix+r.window)
		case r.mentions:
			a.selectBuffer(nil, "")
		default:
			a.selectBuffer(r.net, r.name)
		}
	}
	var onRight func()
	switch {
	case r.header:
		onRight = func() { a.openNetworkContext(r.net) }
	case !r.mentions && r.net != nil:
		onRight = func() { a.openBufferContext(r.net, r.name) }
	}
	draw := func(gtx layout.Context) layout.Dimensions {
		return a.layoutSidebarRowBody(gtx, r, btn, selected)
	}
	if !r.header && !r.mentions && r.net != nil {
		plain := draw
		draw = func(gtx layout.Context) layout.Dimensions { return a.dragRow(gtx, r, plain) }
	}
	if onRight == nil {
		return draw(gtx)
	}
	return a.withContext(gtx, a.contextKey(r.key), draw, onRight)
}

func (a *App) layoutSidebarRowBody(gtx layout.Context, r sbRow, btn *widget.Clickable, selected bool) layout.Dimensions {
	bold := r.unread > 0 || r.hl > 0
	fg := a.col.Fg
	if !selected && !bold && !r.header && !r.mentions {
		fg = a.col.Secondary
	}
	content := func(gtx layout.Context) layout.Dimensions {
		left := unit.Dp(10)
		switch {
		case r.header:
			left = 0
		case r.loose:
		case !r.mentions && a.nested(r.net):
			left = 34
		case !r.mentions:
			left = 22
		}
		return layout.Inset{Left: left, Right: 8, Top: 5, Bottom: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !r.header {
						return layout.Dimensions{}
					}
					c := a.dotColor(r.net)
					return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						size := gtx.Dp(7)
						fillRound(gtx, c, image.Pt(size, size), size/2)
						return layout.Dimensions{Size: image.Pt(size, size)}
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if r.num == 0 {
						return layout.Dimensions{}
					}
					return layout.Inset{Right: 6}.Layout(gtx, a.sans(11, a.col.Muted, strconv.Itoa(r.num)).Layout)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					switch {
					case r.console:
						return oneLine(a.sans(14, fg, "Irkki")).Layout(gtx)
					case r.catchup:
						return oneLine(a.sans(14, fg, "Catch up")).Layout(gtx)
					case r.saved:
						return oneLine(a.sans(14, fg, "Saved")).Layout(gtx)
					case r.help:
						return oneLine(a.sans(14, fg, "Help")).Layout(gtx)
					case r.window != "":
						w := a.windowByKey(r.window)
						if w == nil {
							return layout.Dimensions{}
						}
						return oneLine(a.sans(14, fg, w.title+" · "+w.script)).Layout(gtx)
					case r.mentions:
						return oneLine(a.sans(14, fg, "Mentions")).Layout(gtx)
					case r.header:
						label := a.netLabel(r.net)
						if r.net.Parent != nil {
							label = strings.TrimPrefix(label, r.net.Parent.Label()+" / ")
						}
						return oneLine(a.bold(14, a.col.Fg, label)).Layout(gtx)
					case r.loose:
						return oneLine(a.sans(14, fg, "Irkki @ "+r.net.Label())).Layout(gtx)
					case bold:
						return oneLine(a.bold(14, a.col.Fg, r.name)).Layout(gtx)
					}
					return oneLine(a.sans(14, fg, r.name)).Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if r.header || r.mentions || r.net == nil {
						return layout.Dimensions{}
					}
					return a.listPadlock(gtx, r.net, r.name)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.notifyIndicator(gtx, r)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					switch {
					case r.hl > 0:
						return a.badge(gtx, r.hl, true)
					case r.unread > 0:
						return a.badge(gtx, r.unread, false)
					}
					return layout.Dimensions{}
				}),
			)
		})
	}
	row := func(gtx layout.Context) layout.Dimensions {
		return btn.Layout(gtx, content)
	}
	hovered := btn.Hovered()
	if r.header {
		left := unit.Dp(10)
		if a.nested(r.net) {
			left = 22
		}
		arrow := "▾"
		if a.sidebarTabs && r.net != a.tabOpen() || !a.sidebarTabs && r.net.collapsed {
			arrow = "▸"
		}
		chevron := layout.Inset{Left: left, Right: 6, Top: 5, Bottom: 5}
		icon := func(gtx layout.Context) layout.Dimensions {
			return chevron.Layout(gtx, a.mono(12, a.col.Muted, arrow).Layout)
		}
		// Tabs follow the selection. Only the tree has an independent fold control.
		if a.sidebarTabs {
			row = func(gtx layout.Context) layout.Dimensions {
				return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Rigid(icon), layout.Flexed(1, content))
				})
			}
		} else {
			fold := a.click("fold:" + r.key)
			if fold.Clicked(gtx) {
				r.net.collapsed = !r.net.collapsed
			}
			hovered = hovered || fold.Hovered()
			body := row
			row = func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return fold.Layout(gtx, icon) }),
					layout.Flexed(1, body))
			}
		}
	}
	switch {
	case selected:
		return markedRow(gtx, a.col.Lit, a.col.LitFg, 8, row)
	case hovered:
		return background(gtx, a.col.Hover, 8, row)
	}
	return row(gtx)
}

// ---- center ----------------------------------------------------------------

func (a *App) layoutCenter(gtx layout.Context) layout.Dimensions {
	return a.ordered().
		rigid(a.layoutHeader).
		rigid(a.layoutRecoveryBar).
		flexed(1, a.layoutTranscript).
		rigid(a.layoutTypingRow).
		rigid(a.layoutDraftBar).
		rigid(a.layoutInput).
		layout(gtx, layout.Flex{Axis: layout.Vertical})
}

// layoutTypingRow is the typing row, or nothing in the compact input, whose
// status line already shows it.
func (a *App) layoutTypingRow(gtx layout.Context) layout.Dimensions {
	if a.compactInput {
		return layout.Dimensions{}
	}
	return a.layoutTyping(gtx)
}

// layoutTyping shows who is typing in the buffer, in a row that is always
// reserved so the transcript does not jump.
func (a *App) layoutTyping(gtx layout.Context) layout.Dimensions {
	text := ""
	if n, _ := a.currentBuffer(); n != nil {
		text = n.TypingLine(a.sel.name, time.Now())
	}
	return layout.Inset{Left: 26, Top: 2, Bottom: 0}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		h := gtx.Dp(16)
		gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
		if text == "" {
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, h)}
		}
		return oneLine(a.sans(12, a.col.Muted, text)).Layout(gtx)
	})
}

func (a *App) bufferTitle() (title, sub string) {
	n, b := a.currentBuffer()
	if n == nil {
		if a.sel.name == catchupView {
			return "Catch up", "Unread buffers and mentions, together"
		}
		if a.sel.name == savedView {
			return "Saved", "Bookmarked lines in this session · click a timestamp in chat to add one"
		}
		if a.sel.name == helpView {
			return a.helpTitle()
		}
		if isWindowPane(a.sel.name) {
			return a.windowTitle(a.sel.name)
		}
		if a.sel.name == consoleView {
			return a.consoleTitle()
		}
		return "Mentions", "Lines that mention you, from every network"
	}
	switch {
	case a.sel.name == "Server":
		if _, injected := n.UpstreamStatus(); injected {
			return n.Label(), n.StatusText()
		}
		if n.UpstreamState != "" {
			return n.Label(), n.Status + " · upstream " + n.UpstreamState
		}
		return a.netLabel(n), n.Status
	case isChannel(a.sel.name):
		if details := n.InjectedChannelDetails(a.sel.name); details != "" {
			return a.sel.name + " · " + details, b.Topic
		}
		return a.sel.name, b.Topic
	case n.IsHostWindow(a.sel.name):
		return "Irkki @ " + n.Label(), "The host's own window · commands run on the host"
	}
	return a.sel.name, "Private conversation on " + a.netLabel(n)
}

func (a *App) layoutHeader(gtx layout.Context) layout.Dimensions {
	title, sub := a.bufferTitle()
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(inset(18, 12, 18, 12, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return oneLine(a.bold(14, a.col.Fg, title)).Layout(gtx)
				}),
				layout.Rigid(spacer(12, 0)),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return oneLine(a.sans(14, a.col.Secondary, stripFormatting(sub))).Layout(gtx)
				}),
				layout.Rigid(a.layoutOTRHeader),
			)
		})),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return hline(gtx, a.col.Border) }),
	)
	return dims
}

// visibleEntries returns the indexes of the entries to show, honouring the
// join/part/quit toggle, caching the answer per buffer.
func (a *App) visibleEntries(v *bufView, b *core.Buffer, quiet bool) []int {
	hide := !a.showEvents || quiet
	grouped := !hide && !a.individualEvents
	key := visKey{n: len(b.Entries), dropped: b.Dropped, hideEvents: hide, grouped: grouped}
	if len(b.Entries) > 0 {
		key.first = b.Entries[0].At
	}
	if v.visible != nil && v.visFor == key {
		return v.visible
	}
	v.keepPlace(b)
	v.visible = v.visible[:0]
	for i, e := range b.Entries {
		if hide && e.Kind.Hideable() {
			continue
		}
		v.visible = append(v.visible, i)
	}
	if grouped {
		v.visible = a.groupRuns(v, b, v.visible)
	} else {
		v.groups = nil
	}
	if v.visible == nil {
		v.visible = []int{}
	}
	v.visFor = key
	return v.visible
}

func (a *App) layoutTranscript(gtx layout.Context) layout.Dimensions {
	if a.sel.net == nil {
		switch a.sel.name {
		case catchupView:
			return a.layoutCatchUp(gtx)
		case savedView:
			return a.layoutSaved(gtx)
		case helpView:
			return a.layoutHelp(gtx)
		case consoleView:
			return a.layoutConsole(gtx)
		}
		if isWindowPane(a.sel.name) {
			return a.layoutWindow(gtx)
		}
		return a.layoutMentions(gtx)
	}
	n, b := a.currentBuffer()
	b = n.WeeChatTranscript(b)
	v := n.view(a.sel.name)
	idx := a.visibleEntries(v, b, n.Quiet(a.sel.name))
	// The nick column width scans every line, so keep it until the lines change
	// (visFor is reset whenever they or the display options do).
	if v.nickFor != v.visFor || v.nickFor == (visKey{}) {
		v.nickCols, v.nickFor = nickColumn(b.Entries), v.visFor
	}
	cols := v.nickCols + a.nickExtra()
	hooks := a.rowHooks(v, b, idx)
	v.followNew(b)
	a.applyJump(v, b, idx)
	return inset(18, 6, 12, 6, func(gtx layout.Context) layout.Dimensions {
		// A transcript that fits is drawn from the top; once it overflows the
		// list follows the newest line, like the earlier Fyne client.
		v.list.ScrollToEnd = !v.fits
		if s := n.TakeShift(a.sel.name); s > 0 {
			// Older lines arrived above the view: keep the same lines on screen.
			v.list.Position.First += s
			v.visFor = visKey{}
		}
		if p := v.list.Position; p.First == 0 && p.Offset == 0 && len(b.Entries) > 0 && n.CanLoadOlder(a.sel.name) && !n.HistoryPending(a.sel.name) {
			n.RequestHistory(a.sel.name, true)
		}
		viewport := gtx.Constraints.Max.Y
		v.pageHeight = viewport
		defer func() {
			p := v.list.Position
			fits := p.First == 0 && p.Count == len(idx) && p.Length <= viewport
			if v.fits && !fits {
				v.list.Position.BeforeEnd = false
				gtx.Execute(op.InvalidateCmd{})
			} else if !v.fits && fits {
				gtx.Execute(op.InvalidateCmd{})
			}
			v.fits = fits
			v.nearEnd = nearEnd(p, len(idx), gtx.Dp(followSlack))
			// A relay is told what was read only while the bottom is in view.
			if held := n.Guest() && !v.nearEnd; a.mgr.ViewingHeld != held {
				a.mgr.ViewingHeld = held
				if !held {
					a.markSelectedRead()
				}
			}
		}()
		return material.List(a.th, &v.list).Layout(gtx, len(idx), func(gtx layout.Context, i int) layout.Dimensions {
			e := b.Entries[idx[i]]
			marker := v.hasDivider && !e.At.Before(v.divider) && (i == 0 || b.Entries[idx[i-1]].At.Before(v.divider))
			dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !marker || i == 0 {
						return layout.Dimensions{}
					}
					return a.layoutMarker(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					g := v.groups[idx[i]]
					if g == nil {
						return a.layoutLine(gtx, e, "", cols, hooks(i))
					}
					if !v.groupOpen(g, b) {
						return a.layoutGroup(gtx, v, b, g, cols)
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.layoutGroup(gtx, v, b, g, cols) }),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.layoutLine(gtx, e, "", cols, hooks(i)) }),
					)
				}),
			)
			// Include headings outside layoutLine when mapping a drag between entries.
			rows := v.rowSelection()
			size := rows.drawn[i]
			if size.height == 0 {
				size.height = dims.Size.Y
			}
			size.before = dims.Size.Y - size.height
			rows.drawn[i] = size
			return dims
		})
	})(gtx)
}

// followSlack is how far above the bottom a transcript still follows new lines,
// a little more than one row.
const followSlack = unit.Dp(32)

// nearEnd reports whether at most slack pixels of a list are below the view.
// Rows that were not drawn count with the average height.
func nearEnd(p layout.Position, rows, slack int) bool {
	if rows == 0 || !p.BeforeEnd {
		return true
	}
	return (rows-p.First-p.Count)*p.Length/rows-p.OffsetLast <= slack
}

// followNew scrolls to the end when a line arrives and the view was all but
// there. Gio only follows from the exact last pixel, which a trackpad nudge or
// a scrollbar drag easily misses. Waiting for a new line leaves slow scrolling
// away from the bottom alone.
func (v *bufView) followNew(b *core.Buffer) {
	received := b.Dropped + len(b.Entries)
	if received > v.received && v.nearEnd {
		v.list.Position.BeforeEnd = false
	}
	v.received = received
}

func (a *App) layoutMentions(gtx layout.Context) layout.Dimensions {
	cols := 14 + a.nickExtra()
	return inset(18, 6, 12, 6, func(gtx layout.Context) layout.Dimensions {
		if len(a.mentions) == 0 {
			return layout.Center.Layout(gtx, a.sans(14, a.col.Muted, "No mentions yet.").Layout)
		}
		list := &a.mentionList
		list.Axis, list.ScrollToEnd = layout.Vertical, true
		return material.List(a.th, list).Layout(gtx, len(a.mentions), func(gtx layout.Context, i int) layout.Dimensions {
			m := a.mentions[i]
			return a.layoutLine(gtx, m.entry, m.buffer, cols, nil)
		})
	})(gtx)
}

func (a *App) layoutMarker(gtx layout.Context) layout.Dimensions {
	return layout.Inset{Top: 8, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return hline(gtx, mix(a.col.Bg, a.col.Accent, .30))
			}),
			layout.Rigid(inset(10, 0, 0, 0, func(gtx layout.Context) layout.Dimensions {
				return a.bold(12, a.col.Accent, "New messages").Layout(gtx)
			})),
		)
	})
}

const timeCols = 9

func (a *App) transcriptLine(e core.Entry, source string) line {
	l := splitEntry(e)
	if source == "" && a.sel.net != nil && a.sel.net.WeeChatClock() == "15:04" {
		l.Time = e.At.Local().Format("15:04")
	}
	return l
}

// layoutLine draws one transcript row as timestamp | nick | text columns.
func (a *App) layoutLine(gtx layout.Context, e core.Entry, source string, nickCols int, hook *rowHook) layout.Dimensions {
	l := a.transcriptLine(e, source)
	nickCol := a.col.Fg
	bodyCol := a.col.Fg
	switch l.Kind {
	case lineChat, lineAction:
		if a.colorNicks {
			nickCol = a.col.nick(l.NickColor)
		}
		if l.Kind == lineAction {
			bodyCol = nickCol
		}
	case lineEvent:
		if slot := l.Event.Slot(); slot >= 0 {
			nickCol, bodyCol = a.col.Event[slot], a.col.Event[slot]
		}
	case lineNotice:
		bodyCol = a.col.Secondary
	}
	body := stripFormatting(l.Body)
	raw := l.Body
	if source != "" {
		body = "[" + source + "] " + body
		raw = "[" + source + "] " + raw
	}
	rich := !a.plainChat && hasFormatting(raw)
	art := a.artPieces(body, raw, bodyCol, rich)
	links := openurl.Find(body)
	if e.MOTD && art == nil && source == "" && len(links) == 0 {
		art = a.motdPieces(body, raw, bodyCol, rich)
	}
	if len(links) > 2 {
		links = links[:2]
	}
	previews := a.previewEnabled()
	key := rowKey(e)
	saved, toggle := false, func() {}
	if n, _ := a.currentBuffer(); n != nil && source == "" {
		buffer := a.sel.name
		saved = a.isSaved(n, buffer, e)
		toggle = func() { a.toggleSaved(n, buffer, e) }
	}
	if hook != nil {
		hook.gutter = gtx.Dp(6) + a.stampWidth(gtx) + monoWidth(gtx, chatSize, nickCols) + gtx.Dp(14)
	}
	padding := layout.Inset{Top: 1, Bottom: 1, Left: 6, Right: 2}
	if art != nil || e.MOTD {
		padding.Top, padding.Bottom = 0, 0
	}
	row := func(gtx layout.Context) layout.Dimensions {
		return padding.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.layoutStamp(gtx, l.Time, key, saved, toggle)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return fixedWidth(gtx, monoWidth(gtx, chatSize, nickCols), func(gtx layout.Context) layout.Dimensions {
						return layout.NE.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if e.Lock == "" || l.Kind != lineChat && l.Kind != lineAction {
										return layout.Dimensions{}
									}
									return layout.Inset{Right: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return a.tipPadlock(gtx, tipKey("line:"+key), e.Lock, 12)
									})
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									lbl := oneLine(a.mono(chatSize, nickCol, a.nickLabel(l, source)))
									if source != "" || l.Kind != lineChat && l.Kind != lineAction {
										return lbl.Layout(gtx)
									}
									btn := a.click("nick:" + key)
									if btn.Clicked(gtx) {
										if n, _ := a.currentBuffer(); n != nil {
											a.openNickMenu(n, l.Nick)
										}
									}
									return a.withContext(gtx, a.contextKey("nick:"+key), func(gtx layout.Context) layout.Dimensions {
										return btn.Layout(gtx, lbl.Layout)
									}, func() {
										if n, _ := a.currentBuffer(); n != nil {
											a.openNickPopup(n, l.Nick)
										}
									})
								}),
							)
						})
					})
				}),
				layout.Rigid(spacer(14, 0)),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					// Each row is its own selectable text: click and drag to
					// select, Ctrl/Cmd+C to copy.
					text := func(gtx layout.Context) layout.Dimensions {
						var positions *bodyLayout
						if hook != nil && hook.sel.body != nil &&
							(hook.selected || hook.key == hook.sel.anchor || hook.key == hook.sel.head) {
							positions = new(bodyLayout)
							hook.sel.body.nickCols = nickCols
							prefix := a.selectionPrefix(l, nickCols)
							a.layoutSelectionPrefix(gtx, positions, prefix, hook.gutter)
							defer a.paintBodySelection(gtx, hook, positions, gtx.Dp(padding.Top))
						}
						if art != nil {
							return a.layoutArtBody(gtx, art, positions)
						}
						if rich {
							return a.formattedBody(raw, bodyCol, positions)(gtx)
						}
						lbl := a.mono(chatSize, bodyCol, body)
						lbl.Alignment = text.Start
						lbl.State = a.selectable(key)
						lbl.SelectionColor = a.col.Selection
						if positions != nil {
							positions.label(gtx, lbl, image.Point{})
							lbl.SelectionColor.A = 0
						}
						return lbl.Layout(gtx)
					}
					if len(links) == 0 {
						return text(gtx)
					}
					return besideOrBelow(gtx, monoWidth(gtx, chatSize, minBodyCols), text, a.linkChips(key, links, previews))
				}),
			)
		})
	}
	if source == "" {
		if n, _ := a.currentBuffer(); n != nil {
			buffer, plain := a.sel.name, row
			row = func(gtx layout.Context) layout.Dimensions {
				return a.withContext(gtx, a.contextKey("line:"+key), plain, func() { a.openLineContext(n, buffer, e) })
			}
		}
	}
	if l.Highlight {
		bg := a.col.Highlight
		if hook != nil && hook.selected && hook.sel.active && hook.sel.body == nil {
			bg = a.col.Selection
		}
		return a.layoutRow(gtx, hook, func(gtx layout.Context) layout.Dimensions { return markedRow(gtx, bg, a.col.Mention, 4, row) })
	}
	return a.layoutRow(gtx, hook, row)
}

// minBodyCols is the width, in transcript columns, a message keeps before its
// link chips move under it.
const minBodyCols = 30

// linkChips is the open and preview buttons of a line's links, wrapping when
// they do not fit on one line.
func (a *App) linkChips(key string, links []string, previews bool) layout.Widget {
	chip := func(btn *widget.Clickable, label string, left unit.Dp) layout.Widget {
		return inset(left, 0, 0, 0, func(gtx layout.Context) layout.Dimensions {
			return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				bg := a.col.Hover
				if btn.Hovered() {
					bg = a.col.Lit
				}
				return background(gtx, bg, 8, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 8, Right: 8, Top: 1, Bottom: 1}.Layout(gtx, oneLine(a.sans(12, a.col.LitFg, label)).Layout)
				})
			})
		})
	}
	return func(gtx layout.Context) layout.Dimensions {
		var chips []layout.Widget
		for i, link := range links {
			btn := a.click("link:" + key + strconv.Itoa(i))
			if btn.Clicked(gtx) {
				openLink(link)
			}
			pbtn := a.click("preview:" + key + strconv.Itoa(i))
			if pbtn.Clicked(gtx) {
				a.showPreview(link, isImageURL(link))
			}
			chips = append(chips, chip(btn, "open "+openurl.Short(link, 28), 8))
			if previews {
				label := "preview"
				if isImageURL(link) {
					label = "image"
				}
				chips = append(chips, chip(pbtn, label, 4))
			}
		}
		return flow(gtx, chips)
	}
}

// besideOrBelow puts side to the right of body when that leaves body at least
// minBody pixels, and under it when not.
func besideOrBelow(gtx layout.Context, minBody int, body, side layout.Widget) layout.Dimensions {
	full := gtx.Constraints.Max.X
	m := op.Record(gtx.Ops)
	sgtx := gtx
	sgtx.Constraints.Min = image.Point{}
	sd := side(sgtx)
	sideOps := m.Stop()
	below := full-sd.Size.X < minBody
	bgtx := gtx
	if !below {
		bgtx.Constraints.Max.X = full - sd.Size.X
		bgtx.Constraints.Min.X = bgtx.Constraints.Max.X
	}
	bd := body(bgtx)
	at := image.Pt(bd.Size.X, 0)
	size := image.Pt(bd.Size.X+sd.Size.X, max(bd.Size.Y, sd.Size.Y))
	if below {
		at = image.Pt(0, bd.Size.Y)
		size = image.Pt(max(bd.Size.X, sd.Size.X), bd.Size.Y+sd.Size.Y)
	}
	defer op.Offset(at).Push(gtx.Ops).Pop()
	sideOps.Add(gtx.Ops)
	return layout.Dimensions{Size: size, Baseline: bd.Baseline}
}

// ---- input -----------------------------------------------------------------

func (a *App) inputHint() string {
	n, _ := a.currentBuffer()
	switch {
	case a.onHelp():
		return "Type to filter commands"
	case a.onConsole():
		return a.consoleHint()
	case n == nil && isPane(a.sel.name):
		return "This view is read-only"
	case n == nil:
		return "Mentions are read-only"
	case n.InjectedReadOnly():
		return "Read-only token · commands only"
	case n.IsHostWindow(a.sel.name):
		return "Type a command for the host, e.g. /networks"
	case a.sel.name == "Server":
		return "Type a command, e.g. /join #channel"
	}
	return "Message " + a.sel.name
}

func (a *App) layoutInput(gtx layout.Context) layout.Dimensions {
	if a.compactInput {
		return a.layoutCompactInput(gtx)
	}
	return layout.Inset{Left: 14, Right: 14, Top: 8, Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		focused := gtx.Focused(&a.input)
		border := a.col.fieldBorder()
		if focused {
			border = a.col.Accent
		}
		return layout.Stack{}.Layout(gtx,
			layout.Expanded(func(gtx layout.Context) layout.Dimensions {
				size := gtx.Constraints.Min
				fillRound(gtx, a.col.Input, size, size.Y/2)
				strokeRound(gtx, border, size, size.Y/2, gtx.Dp(1.5))
				return layout.Dimensions{Size: size}
			}),
			layout.Stacked(func(gtx layout.Context) layout.Dimensions {
				dims := layout.Inset{Left: 6, Right: 8, Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return a.ordered().
						rigid(a.targetChip).
						rigid(a.attachButton).
						rigid(spacer(8, 0)).
						flexed(1, func(gtx layout.Context) layout.Dimensions {
							if gtx.Enabled() {
								a.stop(&a.input)
							}
							ed := a.editorStyle(&a.input, a.inputHint(), unit.Sp(chatSize))
							return layout.Inset{Top: 8, Bottom: 8}.Layout(gtx, ed.Layout)
						}).
						rigid(a.sendButton).
						layout(gtx, layout.Flex{Alignment: layout.Middle})
				})
				return dims
			}),
		)
	})
}

// attachButton opens the file picker to share a file in this conversation.
func (a *App) attachButton(gtx layout.Context) layout.Dimensions {
	return a.attachButtonSized(gtx, 30)
}

func (a *App) attachButtonSized(gtx layout.Context, dp unit.Dp) layout.Dimensions {
	if a.attach.Clicked(gtx) {
		a.chooseShareFile()
	}
	d := a.clickable(gtx, &a.attach, 20, func(gtx layout.Context) layout.Dimensions {
		size := gtx.Dp(dp)
		bg := a.col.Hover
		if a.attach.Hovered() {
			bg = a.col.Lit
		}
		fillRound(gtx, bg, image.Pt(size, size), size/2)
		arm, w := size/4, max(2, gtx.Dp(2))
		c := size / 2
		for _, r := range []image.Rectangle{
			{Min: image.Pt(c-arm, c-w/2), Max: image.Pt(c+arm, c-w/2+w)},
			{Min: image.Pt(c-w/2, c-arm), Max: image.Pt(c-w/2+w, c+arm)},
		} {
			func() {
				defer clip.Rect(r).Push(gtx.Ops).Pop()
				fill(gtx, a.col.Fg, r.Max)
			}()
		}
		return layout.Dimensions{Size: image.Pt(size, size)}
	})
	a.tooltip(gtx, &a.attach, a.attach.Hovered(), "Share a file")
	return d
}

func (a *App) sendButton(gtx layout.Context) layout.Dimensions {
	if a.send.Clicked(gtx) {
		a.submitInput()
	}
	d := a.clickable(gtx, &a.send, 20, func(gtx layout.Context) layout.Dimensions {
		size := gtx.Dp(34)
		arrow := a.col.Accent
		if a.send.Hovered() {
			fillRound(gtx, a.col.Lit, image.Pt(size, size), size/2)
			arrow = a.col.LitFg
		}
		// A paper-plane style arrow, drawn as a path (no font has a glyph for it).
		var p clip.Path
		f := func(x, y float32) f32.Point { return f32.Pt(float32(size)*x, float32(size)*y) }
		p.Begin(gtx.Ops)
		p.MoveTo(f(.28, .27))
		p.LineTo(f(.76, .5))
		p.LineTo(f(.28, .73))
		p.LineTo(f(.38, .5))
		p.Close()
		paint.FillShape(gtx.Ops, arrow, clip.Outline{Path: p.End()}.Op())
		return layout.Dimensions{Size: image.Pt(size, size)}
	})
	a.tooltip(gtx, &a.send, a.send.Hovered(), "Send")
	return d
}

// ---- nicklist --------------------------------------------------------------

func (a *App) layoutNicklist(gtx layout.Context, w int) layout.Dimensions {
	gtx.Constraints = layout.Exact(image.Pt(w, gtx.Constraints.Max.Y))
	fill(gtx, a.col.Panel, gtx.Constraints.Max)
	if a.onHelp() {
		return a.layoutHelpSections(gtx)
	}
	n, _ := a.currentBuffer()
	if n == nil {
		// A click earlier in this frame moved the selection off a channel.
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	members := n.State.Roster.Members(a.sel.name)
	rows := groupedNickRows(members, !a.flatNicklist)
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(inset(14, 12, 10, 8, func(gtx layout.Context) layout.Dimensions {
			title := fmt.Sprintf("Members · %d", len(members))
			if !n.State.Roster.Has(a.sel.name) {
				title = "Not in this channel"
			}
			return a.sans(13, a.col.Muted, title).Layout(gtx)
		})),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			a.nicklist.Axis = layout.Vertical
			return inset(6, 0, 4, 6, func(gtx layout.Context) layout.Dimensions {
				return material.List(a.th, &a.nicklist).Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
					return a.layoutNickRow(gtx, n, rows[i])
				})
			})(gtx)
		}),
	)
	size := image.Pt(w, gtx.Constraints.Max.Y)
	func() {
		defer clip.Rect{Max: image.Pt(1, size.Y)}.Push(gtx.Ops).Pop()
		fill(gtx, a.col.Border, size)
	}()
	return layout.Dimensions{Size: size}
}

func (a *App) layoutNickRow(gtx layout.Context, n *network, r nickRow) layout.Dimensions {
	if r.Header != "" {
		return layout.Inset{Left: 8, Top: 8, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return oneLine(a.mono(12, a.col.rank(r.Slot), fmt.Sprintf("%s (%d)", strings.ToUpper(r.Header), r.Count))).Layout(gtx)
		})
	}
	m := r.Member
	prefix := core.HighestPrefix(m.Prefix)
	sym := prefix
	if core.IsWeeChatBackend(n.Profile.Backend) {
		sym = m.Prefix
	}
	if sym == "" {
		sym = " "
	}
	label := m.Nick
	if n.State.Roster.Same(m.Nick, n.State.Nick) {
		label += " (you)"
	}
	if m.Away {
		label += " (away)"
	}
	col := a.col.Fg
	if !a.plainNicklist {
		col = a.col.nick(m.Nick)
		if m.NickColor != "" {
			col = color.NRGBAModel.Convert(appearance.Color(m.NickColor, col, a.palette())).(color.NRGBA)
		}
	}
	if m.Away {
		col = a.col.Muted
	}
	btn := a.click("member:" + n.ID + "\x00" + m.Nick)
	pick := nickPick{n.ID, a.sel.name, m.Nick}
	if btn.Clicked(gtx) {
		a.nickSel = pick
	}
	picked := a.nickSel == pick
	return a.withContext(gtx, a.contextKey("member:"+n.ID+"\x00"+m.Nick), func(gtx layout.Context) layout.Dimensions {
		return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			bg := a.col.Bg
			bg.A = 0
			switch {
			case picked:
				bg = a.col.Lit
			case btn.Hovered():
				bg = a.col.Hover
			}
			return background(gtx, bg, 6, func(gtx layout.Context) layout.Dimensions {
				c := col
				if picked {
					c = a.col.LitFg
				}
				return a.memberRow(gtx, m, sym, label, c)
			})
		})
	}, func() { a.openNickPopup(n, m.Nick) })
}

func (a *App) memberRow(gtx layout.Context, m irc.Member, sym, label string, col color.NRGBA) layout.Dimensions {
	return layout.Inset{Left: 8, Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				rank := a.col.rank(rankSlot(m.Prefix))
				if m.PrefixColor != "" {
					rank = color.NRGBAModel.Convert(appearance.Color(m.PrefixColor, rank, a.palette())).(color.NRGBA)
				}
				return a.mono(13, rank, sym+" ").Layout(gtx)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return oneLine(a.mono(13, col, label)).Layout(gtx)
			}),
		)
	})
}

// openLink opens a URL in the system browser without blocking the frame.
func openLink(link string) { go func() { _ = openurl.Open(link) }() }

// layoutStamp draws a row's timestamp. Clicking it bookmarks the line; a saved
// line shows its time in the accent colour, in bold.
func (a *App) layoutStamp(gtx layout.Context, label, key string, saved bool, toggle func()) layout.Dimensions {
	btn := a.click("stamp:" + key)
	if btn.Clicked(gtx) {
		toggle()
	}
	if a.hideStamps {
		return layout.Dimensions{}
	}
	return fixedWidth(gtx, monoWidth(gtx, chatSize, timeCols), func(gtx layout.Context) layout.Dimensions {
		return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			switch {
			case saved:
				return a.mono(chatSize, a.col.Accent, label).Layout(gtx)
			case btn.Hovered():
				return a.mono(chatSize, a.col.Fg, label).Layout(gtx)
			}
			return a.mono(chatSize, a.col.Timestamp, label).Layout(gtx)
		})
	})
}

// stampWidth is the width of the time column, zero when timestamps are off.
func (a *App) stampWidth(gtx layout.Context) int {
	if a.hideStamps {
		return 0
	}
	return monoWidth(gtx, chatSize, timeCols)
}

// nickExtra is how many characters the nick column grows by for the
// configured prefix, suffix and status symbol.
func (a *App) nickExtra() int { return nickExtra(a.nickPrefix, a.nickSuffix, a.showModes) }

// nickLabel is the speaker of a line as drawn in the nick column: chat lines
// get the configured prefix, status symbol and suffix, everything else keeps
// its marker.
func (a *App) nickLabel(l line, source string) string {
	if l.Kind != lineChat {
		return l.Nick
	}
	mode := ""
	if a.showModes && source == "" {
		if n, _ := a.currentBuffer(); n != nil {
			mode = core.HighestPrefix(n.State.Roster.Prefix(a.sel.name, l.Nick))
		}
	}
	return nickAffix(l.Nick, a.nickPrefix, a.nickSuffix, mode)
}

// keepPlace runs before the visible rows are rebuilt. When trimming dropped
// entries from the top of the buffer, a reader who scrolled up would see the
// text move by one row for each dropped line, because the list position is a
// row number. It moves the position up by the rows that went (the old visible
// list holds indexes into the old Entries, so the rows below the cut are the
// ones that were dropped).
func (v *bufView) keepPlace(b *core.Buffer) {
	gone := b.Dropped - v.dropped
	v.dropped = b.Dropped
	if gone <= 0 || len(v.visible) == 0 {
		return
	}
	rows := sort.SearchInts(v.visible, gone)
	p := &v.list.Position
	if !p.BeforeEnd || rows == 0 {
		return // following the newest line, or nothing visible was dropped
	}
	if p.First < rows {
		p.First, p.Offset = 0, 0
		return
	}
	p.First -= rows
}
