//go:build cgo && !ci

package gioui

import (
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/rnocx/irkki/internal/command"
	"github.com/rnocx/irkki/internal/core"
)

// A menu is a short list of actions in a small overlay. Gio's clickables only
// answer the primary button, so menus open from a plain click (a nickname in
// the member list or beside a chat line) rather than a right click.

type menuItem struct {
	label string
	run   func()
	rule  bool // a thin rule above this item
}

type menuState struct {
	title string
	items []menuItem
	list  widget.List
	// popup menus open at the pointer (a right click) instead of centred.
	popup bool
	at    image.Point
	// above, when set, puts the menu's bottom edge this many pixels over the
	// window's, ending at the pointer: a menu dropped up from a footer button.
	above int
}

func (a *App) openMenu(title string, items []menuItem) {
	m := &menuState{title: title, items: items}
	m.list.Axis = layout.Vertical
	a.menu = m
}

func (a *App) closeMenu() {
	a.menu = nil
	a.wantFocus = true
}

func (a *App) layoutMenu(gtx layout.Context) {
	m := a.menu
	if m.popup {
		a.layoutPopup(gtx)
		return
	}
	if a.modal(gtx, 320, 120, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(oneLine(a.bold(15, a.col.Fg, m.title)).Layout),
			layout.Rigid(spacer(0, 8)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(420))
				return a.list(gtx, &m.list, len(m.items), func(gtx layout.Context, i int) layout.Dimensions {
					return a.menuRow(gtx, i, m.items[i])
				})
			}),
		)
	}) {
		a.closeMenu()
	}
}

func (a *App) menuRow(gtx layout.Context, i int, it menuItem) layout.Dimensions {
	btn := a.click("menu:" + it.label)
	if btn.Clicked(gtx) {
		a.closeMenu()
		it.run()
		return layout.Dimensions{}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !it.rule {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return hline(gtx, a.col.Border) })
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.clickable(gtx, btn, 6, func(gtx layout.Context) layout.Dimensions {
				bg := a.col.Bg
				bg.A = 0
				if btn.Hovered() {
					bg = a.col.Hover
				}
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return background(gtx, bg, 6, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 10, Right: 10, Top: 6, Bottom: 6}.Layout(gtx, oneLine(a.sans(14, a.col.Fg, it.label)).Layout)
				})
			})
		}),
	)
}

// runLine runs a slash command as if it had been typed, without touching the
// input history or the draft.
func (a *App) runLine(text string) {
	inv := command.Parse(text)
	if spec, ok := command.Lookup(inv.Name); ok {
		if err := spec.Check(inv); err != nil {
			a.localNotice(err.Error())
			return
		}
	}
	a.runCommand(inv)
}

// openNickMenu offers what can be done with a person: talk to them, look them
// up, find what they said, ignore them, and, in a channel, moderate.
func (a *App) openNickMenu(n *network, nick string) {
	if n == nil || nick == "" {
		return
	}
	buffer := a.sel.name
	ignored := core.Ignored(n.State.Roster, a.mgr.Prefs.IgnoreRules, nick+"!*@*")
	items := []menuItem{
		{label: "Message " + nick, run: func() { n.Open(nick); a.selectBuffer(n, nick) }},
		{label: "Whois", run: func() { a.runLine("/whois " + nick) }},
		{label: "User info", run: func() { a.runLine("/userinfo " + nick) }},
		{label: "Mention", run: func() {
			a.input.SetText(a.input.Text() + nick + ": ")
			n := len([]rune(a.input.Text()))
			a.input.SetCaret(n, n)
			a.wantFocus = true
		}},
		{label: "Search messages from " + nick, run: func() { a.openSearch(false, "from:"+nick) }},
		{label: "Copy nickname", run: func() { a.copyText(nick) }},
	}
	if ignored {
		items = append(items, menuItem{label: "Unignore", rule: true, run: func() { a.ignoreCommand(true, nick) }})
	} else {
		items = append(items, menuItem{label: "Ignore", rule: true, run: func() { a.ignoreCommand(false, nick) }})
	}
	for _, q := range []string{"version", "ping", "time", "finger"} {
		q := q
		items = append(items, menuItem{label: "CTCP " + strings.ToUpper(q), rule: q == "version", run: func() { a.runLine("/ctcp " + nick + " " + q) }})
	}
	if isChannel(buffer) {
		for i, act := range []string{"op", "deop", "voice", "devoice", "kick", "ban", "unban"} {
			act := act
			items = append(items, menuItem{label: strings.ToUpper(act[:1]) + act[1:] + " " + nick, rule: i == 0, run: func() { a.runLine("/" + act + " " + nick) }})
		}
	}
	// The view can move while the menu is open, and these act on what is shown.
	at := a.sel
	for i := range items {
		if run := items[i].run; items[i].label != "Copy nickname" {
			items[i].run = func() {
				if a.sel != at {
					a.localNotice("Select a nickname again")
					return
				}
				run()
			}
		}
	}
	if n.Guest() {
		items = a.guestNickItems(n, buffer, nick, items)
	}
	a.openMenu(nick, items)
}

// openNickPopup is the nickname menu opened by a right click.
func (a *App) openNickPopup(n *network, nick string) {
	a.openNickMenu(n, nick)
	if a.menu != nil {
		a.menu.popup, a.menu.at = true, a.mouse
	}
}

// openBufferManager is /buffer: every buffer of the network on screen, with
// its place in the order, so hidden ones can be shown again.
func (a *App) openBufferManager(n *network) {
	if n == nil {
		a.localNotice("Select a network first.")
		return
	}
	var all []string
	for _, b := range n.State.Buffers {
		if b.Name != "Server" && !n.Closed.Has(n.State.Roster, b.Name) {
			all = append(all, b.Name)
		}
	}
	all = orderBuffers(all, n.Profile.BufferOrder, n.State.Roster.Fold)
	if len(all) == 0 {
		a.localNotice("No buffers yet.")
		return
	}
	items := make([]menuItem, len(all))
	for i, name := range all {
		name, pos := name, i
		label := name
		if n.IsHidden(name) {
			label += "  [hidden]"
		}
		items[i] = menuItem{label: label, run: func() {
			toggle := "Hide (stay joined)"
			if n.IsHidden(name) {
				toggle = "Show"
			}
			a.openMenu(name, []menuItem{
				{label: "Move up", run: func() { n.Move(name, max(0, pos-1)); a.openBufferManager(n) }},
				{label: "Move down", run: func() { n.Move(name, pos+1); a.openBufferManager(n) }},
				{label: toggle, rule: true, run: func() {
					n.SetHidden(name, !n.IsHidden(name))
					if !n.IsHidden(name) {
						a.selectBuffer(n, name)
					}
				}},
				{label: "Close buffer", run: func() { a.noteLeaving(n, name); n.CloseBuffer(name) }},
			})
		}}
	}
	a.openMenu("Buffers · order is saved", items)
}
