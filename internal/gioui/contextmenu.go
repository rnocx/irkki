//go:build cgo && !ci

package gioui

import (
	"image"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/openurl"
)

// Right-click menus.
//
// widget.Clickable answers only the primary button, so a secondary press is
// read from a pointer handler laid over the widget. The handler uses
// pointer.PassOp, which lets the press go on to the Clickable below, so left
// clicks keep doing what they did. A window-wide handler follows the pointer,
// because a handler over one widget only knows positions inside itself, and
// the menu must open where the pointer is.

// trackMouse keeps a.mouse at the last pointer position, in window pixels. It
// reads what hookMouse's handler was sent, and runs at the top of layoutRoot.
func (a *App) trackMouse(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &a.rootTag, Kinds: pointer.Move | pointer.Drag | pointer.Enter | pointer.Press})
		if !ok {
			break
		}
		if pe, ok := ev.(pointer.Event); ok {
			if pe.Kind == pointer.Press {
				a.kbd = false
				a.tip.dismiss()
			}
			a.mouse = image.Pt(int(pe.Position.X), int(pe.Position.Y))
		}
	}
}

// hookMouse registers the window-wide handler. It must run after everything
// else is drawn: an event reaches the handlers from the topmost one down to
// the first that does not pass, so a handler drawn first would never be told
// about a pointer that is over a button.
func (a *App) hookMouse(gtx layout.Context) {
	area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &a.rootTag)
	pass.Pop()
	area.Pop()
}

// withContext draws w and calls onRight when the secondary button is pressed
// on it. tag identifies the handler and must be stable between frames.
func (a *App) withContext(gtx layout.Context, tag any, w layout.Widget, onRight func()) layout.Dimensions {
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	call := m.Stop()
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press})
		if !ok {
			break
		}
		if pe, ok := ev.(pointer.Event); ok && pe.Buttons.Contain(pointer.ButtonSecondary) && !a.ctxTaken {
			// The innermost widget wins: its handler reads first.
			a.ctxTaken = true
			onRight()
		}
	}
	call.Add(gtx.Ops)
	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, tag)
	pass.Pop()
	area.Pop()
	return dims
}

// contextKey makes the handler tag of a widget. Tags only need to be unique
// and stable, so they come from the same table as the clickables.
func (a *App) contextKey(key string) any { return a.click("ctx:" + key) }

// openPopup shows items in a small menu at the pointer.
func (a *App) openPopup(title string, items []menuItem) {
	a.openMenu(title, items)
	a.menu.popup, a.menu.at = true, a.mouse
}

// layoutPopup draws a menu opened by a right click, next to the pointer and
// kept inside the window. A press outside closes it.
func (a *App) layoutPopup(gtx layout.Context) {
	m := a.menu
	size := gtx.Constraints.Max
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &a.scrim)
	area.Pop()
	outside := false
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &a.scrim, Kinds: pointer.Press}); !ok {
			break
		}
		outside = true
	}
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &a.panelTag, Kinds: pointer.Press}); !ok {
			break
		}
	}
	pgtx := gtx
	pgtx.Constraints = layout.Constraints{Max: image.Pt(min(gtx.Dp(260), size.X-gtx.Dp(16)), size.Y-gtx.Dp(16))}
	rec := op.Record(gtx.Ops)
	dims := layout.UniformInset(8).Layout(pgtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(460))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if m.title == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: 10, Right: 10, Top: 4, Bottom: 6}.Layout(gtx, oneLine(a.bold(13, a.col.Muted, m.title)).Layout)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.list(gtx, &m.list, len(m.items), func(gtx layout.Context, i int) layout.Dimensions {
					return a.menuRow(gtx, i, m.items[i])
				})
			}),
		)
	})
	call := rec.Stop()
	at := m.at
	if m.above > 0 {
		at = image.Pt(at.X-dims.Size.X+gtx.Dp(16), size.Y-m.above-dims.Size.Y-gtx.Dp(2))
	}
	at.X = max(gtx.Dp(8), min(at.X, size.X-dims.Size.X-gtx.Dp(8)))
	at.Y = max(gtx.Dp(8), min(at.Y, size.Y-dims.Size.Y-gtx.Dp(8)))
	defer op.Offset(at).Push(gtx.Ops).Pop()
	fillRound(gtx, a.col.Dialog, dims.Size, gtx.Dp(10))
	strokeRound(gtx, a.col.Border, dims.Size, gtx.Dp(10), gtx.Dp(1))
	panel := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &a.panelTag)
	panel.Pop()
	call.Add(gtx.Ops)
	if outside {
		a.closeMenu()
	}
}

// ---- what each menu holds ---------------------------------------------------

// openBufferContext is the menu of a buffer row in the sidebar.
func (a *App) openBufferContext(n *network, name string) {
	items := []menuItem{
		{label: "Mark as read", run: func() { n.MarkRead(name) }},
	}
	muted := n.Muted(name)
	muteLabel := "Mute"
	if muted {
		muteLabel = "Unmute"
	}
	if core.IsWeeChatBackend(n.Profile.Backend) && name != "Server" {
		muteLabel += " in Irkki"
	}
	items = append(items, menuItem{label: muteLabel, run: func() { n.SetFlag(name, core.FlagMute, !muted) }})
	if name != "Server" && n.WeeChatBufferID(name) > 0 {
		items = append(items, a.weeChatNotifyMenu(n, name))
	}
	if isChannel(name) {
		label := "Hide join/part lines"
		if n.Quiet(name) {
			label = "Show join/part lines"
		}
		items = append(items, menuItem{label: label, run: func() { n.SetFlag(name, core.FlagHideEvents, !n.Quiet(name)) }})
	}
	if name == "Server" {
		items = append(items, menuItem{label: disconnectLabel(n), rule: true, run: func() { a.disconnect(n) }})
		a.openPopup(n.Label()+" · Server", items)
		return
	}
	pos := 0
	for i, b := range n.Buffers() {
		if n.State.Roster.Same(b, name) {
			pos = i - 1 // Buffers() starts with Server
		}
	}
	items = append(items,
		menuItem{label: "Move up", rule: true, run: func() { n.Move(name, max(0, pos-1)) }},
		menuItem{label: "Move down", run: func() { n.Move(name, pos+1) }},
		menuItem{label: "Hide from the list", run: func() {
			n.SetHidden(name, true)
			if a.sel.net == n && n.State.Roster.Same(a.sel.name, name) {
				a.selectBuffer(n, "Server")
			}
		}},
		menuItem{label: "Manage buffers…", run: func() { a.openBufferManager(n) }},
	)
	if isChannel(name) && !n.Guest() {
		items = append(items, menuItem{label: "Channel management…", run: func() { a.openMasks(n, name) }})
	}
	closeLabel := "Close conversation"
	if core.IsWeeChatBackend(n.Profile.Backend) {
		closeLabel = "Close in Irkki"
		if a.sel.net == n && n.State.Roster.Same(a.sel.name, name) {
			items = append(items, menuItem{label: "Manage in WeeChat…", run: func() { a.weeChatManage(n, "") }})
		}
		items = append(items, menuItem{label: "Clear local transcript", rule: true, run: func() {
			b := n.State.Buffer(name)
			b.Entries, b.Lines = nil, nil
			b.SetCounts(0, 0)
		}})
		if isChannel(name) {
			items = append(items, menuItem{label: "Leave channel", run: func() { a.forwardBufferCommand(n, name, "/part") }})
		}
		items = append(items, menuItem{label: "Close in WeeChat", run: func() { a.forwardBufferCommand(n, name, "/buffer close") }})
	} else if isChannel(name) {
		closeLabel = "Leave channel"
	}
	items = append(items, menuItem{label: closeLabel, rule: true, run: func() {
		a.noteLeaving(n, name)
		n.CloseBuffer(name)
		if a.sel.net == n && n.State.Roster.Same(a.sel.name, name) {
			a.selectBuffer(n, "Server")
		}
	}})
	a.openPopup(name, items)
}

// openNetworkContext is the menu of a network header.
func (a *App) openNetworkContext(n *network) {
	toggle := "Collapse"
	if n.collapsed {
		toggle = "Expand"
	}
	var items []menuItem
	if !a.sidebarTabs {
		items = append(items, menuItem{label: toggle, run: func() { n.collapsed = !n.collapsed }})
	}
	if core.IsWeeChatBackend(n.Profile.Backend) {
		items = append(items, menuItem{label: "WeeChat settings…", run: func() { a.weeChatSettings(n) }}, menuItem{label: "WeeChat servers…", run: func() { a.weeChatNetworks(n) }})
	}
	items = append(items, a.bouncerMenu(n)...)
	items = append(items, a.injectedMenu(n)...)
	// A network of an Injected account has no connection of its own here: the
	// entries above tell Injected what to do with it.
	if !n.InjectedGroup() && !(core.IsWeeChatBackend(n.Profile.Backend) && n.Parent != nil) {
		items = append(items,
			menuItem{label: "Reconnect", run: func() { a.connectSaved(n) }},
			menuItem{label: disconnectLabel(n), run: func() { a.disconnect(n) }},
		)
	}
	items = append(items,
		menuItem{label: "Network status", rule: true, run: func() { a.selectBuffer(n, "Server"); a.runLine("/netstatus") }},
	)
	if n.Guest() {
		items = append(items, menuItem{label: "Irkki relays…", run: func() { a.openRelays(a.relayName(n)) }})
	} else {
		items = append(items, menuItem{label: "Connection settings…", run: func() { a.openConnect(n.Profile.ID) }})
	}
	a.openPopup(n.Label(), items)
}

// openLineContext is the menu of a chat line in the transcript.
func (a *App) openLineContext(n *network, buffer string, e core.Entry) {
	l := splitEntry(e)
	body := stripFormatting(l.Body)
	items := []menuItem{
		{label: "Copy line", run: func() { a.copyText(formatPlain(e, "")) }},
		{label: "Copy message text", run: func() { a.copyText(body) }},
	}
	if a.isSaved(n, buffer, e) {
		items = append(items, menuItem{label: "Remove from Saved", run: func() { a.toggleSaved(n, buffer, e) }})
	} else {
		items = append(items, menuItem{label: "Save line", run: func() { a.toggleSaved(n, buffer, e) }})
	}
	if l.Kind == lineChat || l.Kind == lineAction {
		nick := l.Nick
		items = append(items,
			menuItem{label: "Message " + nick, rule: true, run: func() { n.Open(nick); a.selectBuffer(n, nick) }},
			menuItem{label: "Search messages from " + nick, run: func() { a.openSearch(false, "from:"+nick) }},
			menuItem{label: "Nickname menu…", run: func() { a.openNickMenu(n, nick) }},
		)
	}
	for i, link := range openurl.Find(body) {
		if i == 2 {
			break
		}
		link := link
		items = append(items, menuItem{label: "Open " + openurl.Short(link, 30), rule: i == 0, run: func() { openLink(link) }})
	}
	a.openPopup(strings.TrimSpace(l.Time), items)
}
