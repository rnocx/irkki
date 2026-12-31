//go:build cgo && !ci

package gioui

import (
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/session"
)

// The networks behind a bouncer: the Networks tab of the Connections window,
// the sidebar menu entries, and the dialogs that add, change and remove soju
// networks. ZNC only lists its networks; they are managed in ZNC itself.

// hasNetworks reports whether the profile serves other networks.
func (a *App) hasNetworks(r connRow) bool {
	if k := connKinds[kindOf(r.p)]; k.bouncer != "" || k.backend == "weechat" || injectedProfile(r.p) {
		return true
	}
	return r.n != nil && r.n.BouncerKind() != ""
}

// visibleTabs lists the editor tabs of the selected profile, in order.
func (a *App) visibleTabs() []int {
	if r, ok := a.selRow(); ok && a.hasNetworks(r) {
		return []int{tabGeneral, tabLogin, tabChannels, tabNetworks, tabSSH, tabAdvanced}
	}
	return []int{tabGeneral, tabLogin, tabChannels, tabSSH, tabAdvanced}
}

// openNetworks shows the network list of a bouncer or relay.
func (a *App) openNetworks(root *network) {
	a.openConnect(root.ID)
	a.selectConn(root.ID)
	a.connect.tab = tabNetworks
	a.connect.body.ScrollTo(0)
	if root.HasInjectedNetworks() {
		root.RefreshInjected(nil)
	}
}

// bouncerMenu is what the menu of a sidebar network header adds for a bouncer
// account and for the soju networks under it.
func (a *App) bouncerMenu(n *network) []menuItem {
	var items []menuItem
	switch {
	case n.Parent == nil && n.BouncerKind() != "":
		if n.CanManageNetworks() {
			items = append(items, menuItem{label: "Add network…", run: func() { a.openUpstreamEditor(n, "") }})
		}
		items = append(items, menuItem{label: "Networks…", run: func() { a.openNetworks(n) }})
		if n.Ready {
			items = append(items, menuItem{label: "Refresh networks", run: func() { n.Discover() }})
		}
	case n.Parent != nil && n.Parent.BouncerKind() == "soju":
		root, id := a.netOf(n.Parent), n.Profile.NetworkID
		if root.CanManageNetworks() {
			items = append(items,
				menuItem{label: "Edit network…", run: func() { a.openUpstreamEditor(root, id) }},
				menuItem{label: "Remove network…", run: func() { a.confirmRemoveUpstream(root, id) }},
			)
		}
	}
	return items
}

// ---- the Networks tab --------------------------------------------------------

// upstreamState is the label of one network: our connection to it first, then
// what the bouncer says about its own.
func upstreamState(u session.Upstream) (string, tone) {
	c := u.Child
	if c == nil || !c.Listed() && c.Parent.Listed() {
		return "Detached", toneIdle
	}
	if ph := c.Phase(); ph != session.PhaseConnected {
		return connState(ph, false)
	}
	if s := u.State; s != "" && !strings.EqualFold(s, "connected") {
		return strings.ToUpper(s[:1]) + s[1:], toneWarn
	}
	return "Online", toneOK
}

// upstreamAddress is "host:port · TLS · nick" as far as the bouncer told.
func upstreamAddress(u session.Upstream) string {
	if u.Host == "" {
		return ""
	}
	text := u.Host
	if u.Port > 0 {
		text += ":" + strconv.Itoa(u.Port)
	}
	if u.TLS {
		text += " · TLS"
	} else {
		text += " · no TLS"
	}
	if u.Nickname != "" {
		text += " · " + u.Nickname
	}
	return text
}

func (a *App) networkItems(r connRow) []layout.Widget {
	if r.p.Backend == "weechat" {
		if r.n == nil || r.n.Relay == nil {
			return []layout.Widget{a.note("Connect to WeeChat to manage its servers.")}
		}
		items := []layout.Widget{func(gtx layout.Context) layout.Dimensions {
			button := a.click("weechat:manage:" + r.id)
			if button.Clicked(gtx) {
				a.weeChatNetworks(r.n)
			}
			return a.button(button, "Manage WeeChat servers…", true)(gtx)
		}}
		for _, name := range r.n.WeeChatServers() {
			items = append(items, a.note(name))
		}
		return items
	}
	if injectedProfile(r.p) {
		return a.injectedItems(r)
	}
	kind := connKinds[kindOf(r.p)].bouncer
	var list []session.Upstream
	online := false
	if r.n != nil {
		list = r.n.Upstreams()
		online = r.n.Phase() == session.PhaseConnected
		if k := r.n.BouncerKind(); k != "" {
			kind = k
		}
	}
	items := []layout.Widget{a.networksHeader(r, kind, online)}
	switch kind {
	case "soju":
		if !online {
			items = append(items, a.note("Connect to this soju account to add, change or remove its networks."))
		} else if !r.n.CanManageNetworks() {
			items = append(items, a.note("This server did not offer soju's network list. Use your account username without /network, then reconnect."))
		}
	case "znc":
		items = append(items, a.note("Networks are added and removed in ZNC itself (its web admin or *status). Refresh the list after you change them."))
	}
	if len(list) == 0 {
		msg := "Connect to list the networks this account serves."
		if online {
			msg = "No networks yet. They appear here as the server reports them."
		}
		return append(items, a.note(msg))
	}
	for _, u := range list {
		items = append(items, a.upstreamCard(r.n, u))
	}
	return items
}

// networksHeader is the title of the tab with the actions on the whole list.
func (a *App) networksHeader(r connRow, kind string, online bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		add, refresh := a.click("up:add:"+r.id), a.click("up:refresh:"+r.id)
		bouncer := kind != ""
		if refresh.Clicked(gtx) && online && bouncer {
			r.n.Discover()
		}
		if add.Clicked(gtx) && r.n != nil && r.n.CanManageNetworks() {
			a.openUpstreamEditor(r.n, "")
		}
		children := []layout.FlexChild{layout.Flexed(1, a.bold(14, a.col.Fg, "Networks").Layout)}
		if online && bouncer {
			children = append(children, layout.Rigid(a.button(refresh, "Refresh", false)))
		}
		if r.n != nil && r.n.CanManageNetworks() {
			children = append(children, layout.Rigid(spacer(8, 0)), layout.Rigid(a.button(add, "+ Add network", true)))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	}
}

// upstreamCard is one network: who it is, its state, and what can be done.
func (a *App) upstreamCard(root *network, u session.Upstream) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		key := "up:" + root.ID + "\x00" + u.ID + ":"
		open, toggle := a.click(key+"open"), a.click(key+"toggle")
		edit, remove := a.click(key+"edit"), a.click(key+"remove")
		state, t := upstreamState(u)
		online := root.Phase() == session.PhaseConnected
		bouncer := root.BouncerKind() != ""
		attached := u.Child != nil && u.Child.Listed()
		// A connection that gave up is still listed, and can be tried again.
		running := attached && u.Child.Phase() != session.PhaseOffline
		if open.Clicked(gtx) && attached {
			a.closeConnect()
			a.selectBuffer(a.netOf(u.Child), "Server")
		}
		if toggle.Clicked(gtx) && online && bouncer {
			if running {
				a.disconnect(a.netOf(u.Child))
			} else {
				root.AttachUpstream(u.ID)
			}
		}
		if edit.Clicked(gtx) && root.CanManageNetworks() {
			a.openUpstreamEditor(root, u.ID)
		}
		if remove.Clicked(gtx) && root.CanManageNetworks() {
			a.confirmRemoveUpstream(root, u.ID)
		}
		var buttons []layout.FlexChild
		add := func(b *widget.Clickable, label string) {
			if len(buttons) > 0 {
				buttons = append(buttons, layout.Rigid(spacer(8, 0)))
			}
			buttons = append(buttons, layout.Rigid(a.button(b, label, false)))
		}
		if attached {
			add(open, "Open")
		}
		if online && bouncer {
			add(toggle, hintIf(running, "Disconnect", "Connect"))
		}
		if root.CanManageNetworks() {
			add(edit, "Edit…")
			buttons = append(buttons, layout.Rigid(spacer(8, 0)), layout.Rigid(a.dangerButton(remove, "Remove…", false)))
		}
		rows := []layout.Widget{func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.avatar(gtx, u.Name, 30) }),
				layout.Rigid(spacer(10, 0)),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					lines := []layout.FlexChild{layout.Rigid(ellipsize(a.bold(14, a.col.Fg, u.Name)).Layout)}
					if s := upstreamAddress(u); s != "" {
						lines = append(lines, layout.Rigid(ellipsize(a.mono(11, a.col.Muted, s)).Layout))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
				}),
				layout.Rigid(spacer(8, 0)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.stateLabel(gtx, state, t, 12) }),
			)
		}}
		if u.Error != "" {
			rows = append(rows, a.sans(12, a.col.ANSI[1], u.Error).Layout)
		}
		if len(buttons) > 0 {
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				return rightAlign(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx, buttons...)
				})
			})
		}
		return a.card(rows...)(gtx)
	}
}

// ---- dialogs -----------------------------------------------------------------

// upstreamForm is what the network editor holds.
type upstreamForm struct {
	name, host, port, nick, user, real, pass string
	tls                                      bool
}

// build checks the form and turns it into a request. old is the network being
// changed, zero for a new one.
func (f upstreamForm) build(old session.Upstream) (irc.BouncerNetwork, string) {
	u := irc.BouncerNetwork{
		ID: old.ID, Name: strings.TrimSpace(f.name), Host: strings.TrimSpace(f.host), TLS: f.tls,
		Nickname: strings.TrimSpace(f.nick), Username: strings.TrimSpace(f.user), Realname: strings.TrimSpace(f.real), Password: f.pass,
	}
	port := strings.TrimSpace(f.port)
	if port == "" {
		port = defaultPort(f.tls)
	}
	n, err := strconv.Atoi(port)
	u.Port = n
	switch {
	case u.Name == "":
		return u, "Give the network a name."
	case u.Host == "":
		return u, "Enter the server, such as irc.libera.chat."
	case strings.ContainsAny(u.Host, " \t/@"):
		return u, "Enter the host name only; the port goes in its own field."
	case err != nil || n < 1 || n > 65535:
		return u, "Use a port from 1 to 65535."
	case strings.ContainsAny(u.Nickname, " :"):
		return u, "A nickname cannot contain spaces or colons."
	}
	for _, c := range []struct{ key, was, now string }{
		{"nickname", old.Nickname, u.Nickname}, {"username", old.Username, u.Username}, {"realname", old.Realname, u.Realname},
	} {
		if c.was != "" && c.now == "" {
			u.Clear = append(u.Clear, c.key)
		}
	}
	return u, ""
}

// openUpstreamEditor adds a soju network (id "") or changes one.
func (a *App) openUpstreamEditor(root *network, id string) {
	old := session.Upstream{}
	title, port := "Add network", ""
	tls := &widget.Bool{Value: true}
	if id != "" {
		found, ok := root.Upstream(id)
		if !ok {
			a.showNotice("soju network", "soju no longer lists this network.")
			return
		}
		old.DiscoveredNetwork = found
		title, tls.Value = "Edit network", found.TLS
		if found.Port > 0 {
			port = strconv.Itoa(found.Port)
		}
	}
	rows := []*dlgRow{
		textRow("Name", "Libera", false, old.Name),
		textRow("Server", "irc.libera.chat", false, old.Host),
		textRow("Port", "6697, or 6667 without TLS", false, port),
		{label: "Security", check: tls, text: "Use TLS"},
		textRow("Nickname", "soju's default", false, old.Nickname),
		textRow("Username", "optional", false, old.Username),
		textRow("Real name", "optional", false, old.Realname),
		textRow("Server password", hintIf(id == "", "optional", "blank keeps the current one"), true, ""),
	}
	d := &dialogState{title: title, rows: rows, width: 520, scrollRows: true, rowsMax: 400,
		paras: []string{"soju connects to this network for you. Changes go to your account on " + root.Label() + "." + guestWarning(root.Profile)}}
	save := &dlgAction{label: "Save", primary: true}
	save.run = func() {
		text := func(i int) string { return rows[i].ed.Text() }
		u, problem := upstreamForm{
			name: text(0), host: text(1), port: text(2), tls: tls.Value,
			nick: text(4), user: text(5), real: text(6), pass: text(7),
		}.build(old)
		if problem != "" {
			d.err = problem
			return
		}
		d.err, save.disabled, save.label = "", true, "Saving…"
		done := a.upstreamDone(d, func() { save.disabled, save.label = false, "Save" })
		if id == "" {
			root.AddUpstream(u, done)
		} else {
			root.ChangeUpstream(u, done)
		}
	}
	d.actions = []*dlgAction{{label: "Cancel", run: a.closeDialog}, save}
	a.openDialog(d)
}

// confirmRemoveUpstream asks before deleting a soju network.
func (a *App) confirmRemoveUpstream(root *network, id string) {
	found, ok := root.Upstream(id)
	if !ok {
		a.showNotice("soju network", "soju no longer lists this network.")
		return
	}
	d := &dialogState{title: "Remove network", width: 480,
		paras: []string{"Remove “" + found.Name + "” from your soju account? soju disconnects from it and deletes its settings for every client. This cannot be undone."}}
	remove := &dlgAction{label: "Remove", primary: true}
	remove.run = func() {
		d.err, remove.disabled, remove.label = "", true, "Removing…"
		root.RemoveUpstream(id, a.upstreamDone(d, func() { remove.disabled, remove.label = false, "Remove" }))
	}
	d.actions = []*dlgAction{{label: "Cancel", run: a.closeDialog}, remove}
	a.openDialog(d)
}

// upstreamDone closes the dialog when soju accepted the change and shows its
// refusal in it otherwise.
func (a *App) upstreamDone(d *dialogState, retry func()) func(error) {
	return a.networkDone("soju network", d, retry)
}

// networkDone is the answer to a dialog that changes a network. A dialog
// closed meanwhile gets a notice instead.
func (a *App) networkDone(title string, d *dialogState, retry func()) func(error) {
	return func(err error) {
		switch {
		case err == nil:
			if a.dlg == d {
				a.closeDialog()
			}
		case a.dlg == d:
			retry()
			d.err = err.Error()
		default:
			a.showNotice(title, err.Error())
		}
	}
}
