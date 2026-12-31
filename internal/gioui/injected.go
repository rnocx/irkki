//go:build cgo && !ci

package gioui

import (
	"errors"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/injected"
	"github.com/rnocx/irkki/internal/session"
)

// The networks of an Injected account in the same places as a bouncer's: the
// Networks tab of the Connections window, the sidebar menus and the dialogs.
// Connect and Disconnect here move the account's connection to the network,
// for every client, not only Irkki's view of it.

const (
	injectedTitle    = "Injected network"
	injectedScopeMsg = "This API token does not have the manage scope, so networks can only be viewed. To change them, create a token with manage access under Injected's Account settings → API tokens and reconnect with it."
)

func injectedProfile(p core.Profile) bool { return core.IsInjectedBackend(p.Backend) }

// injectedMenu is what the menu of a sidebar header adds for an Injected
// account and for the networks under it.
func (a *App) injectedMenu(n *network) []menuItem {
	if !n.HasInjectedNetworks() {
		return nil
	}
	if n.Parent == nil {
		var items []menuItem
		if n.CanManageInjected() {
			items = append(items, menuItem{label: "Add network…", run: func() { a.openInjectedEditor(n, "") }})
		}
		return append(items,
			menuItem{label: "Networks…", run: func() { a.openNetworks(n) }},
			menuItem{label: "Refresh networks", run: func() { n.RefreshInjected(nil) }},
		)
	}
	id, ok := n.InjectedID()
	if !ok || !n.CanManageInjected() {
		return nil
	}
	root := a.netOf(n.Parent)
	var items []menuItem
	for _, action := range session.NetworkActions(n.UpstreamState) {
		items = append(items, menuItem{label: actionLabel(action) + " network", run: func() { a.controlInjected(root, id, action) }})
	}
	items = append(items, menuItem{label: "Edit network…", rule: true, run: func() { a.withInjected(root, id, func() { a.openInjectedEditor(root, id) }) }})
	if known, ok := root.InjectedNetwork(id); !ok || !known.Bouncer {
		items = append(items, menuItem{label: "Remove network…", run: func() { a.withInjected(root, id, func() { a.confirmRemoveInjected(root, id) }) }})
	}
	return items
}

// actionLabel is the word for a network action on a button or in a menu.
func actionLabel(action session.NetworkAction) string {
	return strings.ToUpper(string(action[:1])) + string(action[1:])
}

// withInjected runs fn once the network id is in the list, reading it first
// if it has not been.
func (a *App) withInjected(root *network, id string, fn func()) {
	if _, ok := root.InjectedNetwork(id); ok {
		fn()
		return
	}
	root.RefreshInjected(func(err error) {
		if err != nil {
			a.showNotice(injectedTitle, err.Error())
			return
		}
		if _, ok := root.InjectedNetwork(id); !ok {
			a.showNotice(injectedTitle, "Injected no longer lists this network.")
			return
		}
		fn()
	})
}

func (a *App) controlInjected(root *network, id string, action session.NetworkAction) {
	root.ControlInjected(id, action, func(err error) {
		if err != nil {
			a.showNotice(injectedTitle, err.Error())
		}
	})
}

func (a *App) controlInjectedGroup(n *network, action session.NetworkAction) {
	n.ControlInjectedGroup(action, func(err error) {
		if err != nil {
			a.showNotice(injectedTitle, err.Error())
		}
	})
}

// disconnectLabel says what disconnect does to n.
func disconnectLabel(n *network) string {
	switch {
	case n == nil:
	case n.InjectedGroup():
		return "Disconnect " + n.InjectedGroupName() + " on Injected"
	case n.Guest():
		// The host's own connections stay up.
		return "Disconnect the relay"
	case n.Parent == nil && injectedProfile(n.Profile):
		return "Disconnect from Injected"
	}
	return "Disconnect"
}

// ---- the Networks tab --------------------------------------------------------

// injectedState is the label of one network from what Injected says about it.
func injectedState(s injected.NetworkState) (string, tone) {
	switch strings.ToLower(s.Status) {
	case "":
		return "Unknown", toneIdle
	case "connected":
		return "Online", toneOK
	case "disconnected":
		return "Disconnected", toneIdle
	case "error":
		return "Error", toneBad
	}
	return strings.ToUpper(s.Status[:1]) + s.Status[1:], toneWarn
}

func injectedAddress(n injected.Network, state injected.NetworkState) string {
	text := n.Host + ":" + strconv.Itoa(n.Port)
	if n.SSL {
		text += " · TLS"
		if n.AcceptInvalidCert {
			text += ", certificate not checked"
		}
	} else {
		text += " · no TLS"
	}
	n.State = state
	if details := n.Details(); details != "" {
		text += " · " + details
	}
	return text
}

func (a *App) injectedItems(r connRow) []layout.Widget {
	var list session.InjectedNetworks
	online, manage := false, false
	if r.n != nil && r.n.HasInjectedNetworks() {
		online, manage = true, r.n.CanManageInjected()
		list = r.n.InjectedNetworks()
		if !list.Loaded && !list.Loading && list.Err == "" {
			r.n.RefreshInjected(nil)
			list = r.n.InjectedNetworks()
		}
	}
	items := []layout.Widget{a.injectedHeader(r, online, manage)}
	if !online {
		return append(items, a.note("Connect to this Injected account to list, add and change its networks."))
	}
	if info := r.n.InjectedAccount(); info != "" {
		items = append(items, a.note(info))
	}
	items = append(items, a.note("Joining or leaving a channel changes auto-join on every Injected client."))
	if !manage {
		items = append(items, a.note(injectedScopeMsg))
	}
	if list.Err != "" {
		items = append(items, a.sans(12, a.col.ANSI[1], list.Err).Layout)
	}
	switch {
	case !list.Loaded && list.Loading:
		return append(items, a.note("Loading networks…"))
	case list.Loaded && len(list.Networks) == 0:
		return append(items, a.note("This account has no networks yet."))
	}
	for _, network := range list.Networks {
		items = append(items, a.injectedCard(r.n, network, manage))
	}
	return items
}

// inactive draws a button that cannot be used.
func (a *App) inactive(label string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return background(gtx, mix(a.col.Hover, a.col.Bg, .5), 16, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 14, Right: 14, Top: 7, Bottom: 7}.Layout(gtx, a.bold(13, a.col.Muted, label).Layout)
		})
	}
}

func (a *App) injectedHeader(r connRow, online, manage bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		add, refresh := a.click("in:add:"+r.id), a.click("in:refresh:"+r.id)
		if refresh.Clicked(gtx) && online {
			r.n.RefreshInjected(nil)
		}
		if add.Clicked(gtx) && manage {
			a.openInjectedEditor(r.n, "")
		}
		children := []layout.FlexChild{layout.Flexed(1, a.bold(14, a.col.Fg, "Networks").Layout)}
		if online {
			w := a.inactive("+ Add network")
			if manage {
				w = a.button(add, "+ Add network", true)
			}
			children = append(children, layout.Rigid(a.button(refresh, "Refresh", false)), layout.Rigid(spacer(8, 0)), layout.Rigid(w))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	}
}

func (a *App) injectedCard(root *network, n session.InjectedNetwork, manage bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		key := "in:" + root.ID + "\x00" + n.ID + ":"
		open, connect := a.click(key+"open"), a.click(key+"connect")
		disconnect, reconnect := a.click(key+"disconnect"), a.click(key+"reconnect")
		edit, remove := a.click(key+"edit"), a.click(key+"remove")
		name := n.Name
		if name == "" {
			name = n.Host
		}
		state, t := injectedState(n.State)
		if open.Clicked(gtx) && n.Child != nil {
			a.closeConnect()
			a.selectBuffer(a.netOf(n.Child), "Server")
		}
		if manage {
			if connect.Clicked(gtx) {
				a.controlInjected(root, n.ID, session.NetworkConnect)
			}
			if disconnect.Clicked(gtx) {
				a.controlInjected(root, n.ID, session.NetworkDisconnect)
			}
			if reconnect.Clicked(gtx) {
				a.controlInjected(root, n.ID, session.NetworkReconnect)
			}
			if edit.Clicked(gtx) {
				a.openInjectedEditor(root, n.ID)
			}
			if remove.Clicked(gtx) && !n.Bouncer {
				a.confirmRemoveInjected(root, n.ID)
			}
		}
		var buttons []layout.Widget
		add := func(b *widget.Clickable, label string) {
			if manage {
				buttons = append(buttons, a.button(b, label, false))
			} else {
				buttons = append(buttons, a.inactive(label))
			}
		}
		if n.Child != nil {
			buttons = append(buttons, a.button(open, "Open", false))
		}
		clicks := map[session.NetworkAction]*widget.Clickable{
			session.NetworkConnect: connect, session.NetworkDisconnect: disconnect, session.NetworkReconnect: reconnect,
		}
		for _, action := range session.NetworkActions(n.State.Status) {
			add(clicks[action], actionLabel(action))
		}
		add(edit, "Edit…")
		if manage && !n.Bouncer {
			buttons = append(buttons, a.dangerButton(remove, "Remove…", false))
		} else {
			buttons = append(buttons, a.inactive("Remove…"))
		}
		rows := []layout.Widget{func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.avatar(gtx, name, 30) }),
				layout.Rigid(spacer(10, 0)),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(ellipsize(a.bold(14, a.col.Fg, name)).Layout),
						layout.Rigid(ellipsize(a.mono(11, a.col.Muted, injectedAddress(n.Network, n.State))).Layout),
					)
				}),
				layout.Rigid(spacer(8, 0)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.stateLabel(gtx, state, t, 12) }),
			)
		}}
		if n.Bouncer {
			rows = append(rows, a.note(injected.ErrManagedZNC.Error()))
		}
		if n.State.LastError != "" {
			rows = append(rows, a.sans(12, a.col.ANSI[1], n.State.LastError).Layout)
		}
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return rightAlign(gtx, func(gtx layout.Context) layout.Dimensions {
				children := make([]layout.FlexChild, 0, 2*len(buttons))
				for i, b := range buttons {
					if i > 0 {
						children = append(children, layout.Rigid(spacer(8, 0)))
					}
					children = append(children, layout.Rigid(b))
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
			})
		})
		return a.card(rows...)(gtx)
	}
}

// ---- dialogs -----------------------------------------------------------------

// injectedForm is what the network editor holds. Passwords and perform
// commands are never sent back by Injected, so a blank one keeps what it has.
type injectedForm struct {
	name, host, port, nick, user, real, pass, saslUser, saslPass, autoJoin, perform string
	tls, invalidCert, autoConnect, clearPerform                                     bool
}

// build checks the form and applies it to old, the listed network being
// changed or the zero value for a new one.
func (f injectedForm) build(old injected.Network) (injected.Network, string) {
	n := old
	n.Name, n.Host, n.Nickname = strings.TrimSpace(f.name), strings.TrimSpace(f.host), strings.TrimSpace(f.nick)
	n.Username, n.Realname = strings.TrimSpace(f.user), strings.TrimSpace(f.real)
	n.SASLUsername = strings.TrimSpace(f.saslUser)
	n.SSL, n.AcceptInvalidCert, n.AutoConnect = f.tls, f.invalidCert, f.autoConnect
	n.Password, n.SASLPassword = f.pass, f.saslPass
	port := strings.TrimSpace(f.port)
	if port == "" {
		port = defaultPort(f.tls)
	}
	number, err := strconv.Atoi(port)
	n.Port = number
	switch {
	case n.Host == "":
		return n, "Enter the server, such as irc.libera.chat."
	case strings.ContainsAny(n.Host, " \t/@"):
		return n, "Enter the host name only; the port goes in its own field."
	case err != nil || number < 1 || number > 65535:
		return n, "Use a port from 1 to 65535."
	case n.Nickname == "":
		return n, "Enter a nickname."
	case strings.ContainsAny(n.Nickname, " :"):
		return n, "A nickname cannot contain spaces or colons."
	}
	n.SetStartup(f.autoJoin, f.perform, f.clearPerform)
	return n, ""
}

// openInjectedEditor adds a network to the account (id "") or changes one.
func (a *App) openInjectedEditor(root *network, id string) {
	if !root.CanManageInjected() {
		a.showNotice(injectedTitle, injectedScopeMsg)
		return
	}
	old := injected.Network{SSL: true, AutoConnect: true, FloodProtection: injected.DefaultFlood()}
	title, port := "Add network", ""
	if id != "" {
		found, ok := root.InjectedNetwork(id)
		if !ok {
			a.showNotice(injectedTitle, "Injected no longer lists this network.")
			return
		}
		old, title = found.Network, "Edit network"
		port = strconv.Itoa(old.Port)
	}
	secretHint := func(set bool) string {
		if set {
			return "set · blank keeps it"
		}
		return "optional"
	}
	tls, invalid := &widget.Bool{Value: old.SSL}, &widget.Bool{Value: old.AcceptInvalidCert}
	auto, clearPerform := &widget.Bool{Value: old.AutoConnect}, &widget.Bool{}
	name := textRow("Name", "Libera", false, old.Name)
	host := textRow("Server", "irc.libera.chat", false, old.Host)
	portRow := textRow("Port", "6697, or 6667 without TLS", false, port)
	nick := textRow("Nickname", "required", false, old.Nickname)
	user := textRow("Username", "optional", false, old.Username)
	real := textRow("Real name", "optional", false, old.Realname)
	pass := textRow("Server password", secretHint(old.HasPassword), true, "")
	saslUser := textRow("SASL username", "optional", false, old.SASLUsername)
	saslPass := textRow("SASL password", secretHint(old.HasSASLPassword), true, "")
	join := textRow("Auto-join", "#one, #two", false, strings.Join(old.AutoJoinChannels, ", "))
	performHint := "one command per line"
	if old.PerformCommandCount > 0 && len(old.PerformCommands) == 0 {
		performHint = plural(old.PerformCommandCount, "command", "commands") + " set · blank keeps them"
	}
	perform := textRow("Perform", performHint, false, "")
	// Several lines: Enter starts a new one.
	perform.ed.SingleLine, perform.ed.Submit = false, false
	keep, flood := &widget.Bool{Value: old.KeepNick}, &widget.Bool{Value: old.FloodProtection.Enabled}
	count, ms := old.FloodProtection.Fields()
	burst := textRow("Burst count", "lines", false, count)
	interval := textRow("Interval (ms)", "milliseconds", false, ms)
	rows := []*dlgRow{name, host, portRow,
		{label: "Security", check: tls, text: "Use TLS"},
		{label: "", check: invalid, text: "Accept an invalid certificate"},
		nick, user, real, pass, saslUser, saslPass,
		{label: "Startup", check: auto, text: "Connect automatically"},
		join, perform,
	}
	if old.PerformCommandCount > 0 {
		rows = append(rows, &dlgRow{label: "", check: clearPerform, text: "Remove the stored perform commands"})
	}
	rows = append(rows, &dlgRow{label: "Advanced", check: keep, text: "Reclaim nickname when available"}, &dlgRow{check: flood, text: "Flood protection"}, burst, interval)
	paras := []string{"Injected connects to this network for you. Changes apply to your account on " + root.Label() + "." + guestWarning(root.Profile)}
	if id != "" {
		paras = append(paras, injected.DestinationWarning)
	}
	d := &dialogState{title: title, rows: rows, width: 520, scrollRows: true, rowsMax: 400, paras: paras}
	save := &dlgAction{label: "Save", primary: true}
	save.run = func() {
		text := func(r *dlgRow) string { return r.ed.Text() }
		n, problem := injectedForm{
			name: text(name), host: text(host), port: text(portRow), nick: text(nick), user: text(user), real: text(real),
			pass: text(pass), saslUser: text(saslUser), saslPass: text(saslPass), autoJoin: text(join), perform: text(perform),
			tls: tls.Value, invalidCert: invalid.Value, autoConnect: auto.Value, clearPerform: clearPerform.Value,
		}.build(old)
		if problem != "" {
			d.err = problem
			return
		}
		n.KeepNick = keep.Value
		if flood.Value != old.FloodProtection.Enabled || text(burst) != count || text(interval) != ms {
			settings, err := injected.ParseFlood(flood.Value, text(burst), text(interval))
			if err != nil {
				d.err = err.Error()
				return
			}
			n.FloodProtection = settings
		}
		d.err, save.disabled, save.label = "", true, "Saving…"
		root.SaveInjected(n, a.injectedDone(d, func() { save.disabled, save.label = false, "Save" }))
	}
	d.actions = []*dlgAction{{label: "Cancel", run: a.closeDialog}, save}
	a.openDialog(d)
}

// confirmRemoveInjected asks before deleting a network from the account.
func (a *App) confirmRemoveInjected(root *network, id string) {
	if !root.CanManageInjected() {
		a.showNotice(injectedTitle, injectedScopeMsg)
		return
	}
	found, ok := root.InjectedNetwork(id)
	if !ok {
		a.showNotice(injectedTitle, "Injected no longer lists this network.")
		return
	}
	if found.Bouncer {
		a.showNotice(injectedTitle, injected.ErrManagedZNC.Error())
		return
	}
	name := found.Name
	if name == "" {
		name = found.Host
	}
	d := &dialogState{title: "Remove network", width: 480,
		paras: []string{"Remove “" + name + "” from your Injected account? Injected disconnects from it and deletes its settings for every client. This cannot be undone."}}
	remove := &dlgAction{label: "Remove", primary: true}
	remove.run = func() {
		d.err, remove.disabled, remove.label = "", true, "Removing…"
		root.RemoveInjected(id, a.injectedDone(d, func() { remove.disabled, remove.label = false, "Remove" }))
	}
	d.actions = []*dlgAction{{label: "Cancel", run: a.closeDialog}, remove}
	a.openDialog(d)
}

// injectedDone closes the dialog when Injected accepted the change and shows
// its refusal in it otherwise.
func (a *App) injectedDone(d *dialogState, retry func()) func(error) {
	done := a.networkDone(injectedTitle, d, retry)
	return func(err error) {
		// Saved all the same: saving again would add it twice.
		var saved *injected.ConnectError
		if errors.As(err, &saved) {
			if a.dlg == d {
				a.closeDialog()
			}
			a.showNotice(injectedTitle, saved.Error())
			return
		}
		done(err)
	}
}

func (a *App) checkInjectedToken(r connRow) {
	f := &a.connect.form
	p := r.p
	p.Backend = "injected-api"
	p.Address = f.target()
	p.DisableTLS = !f.tls.Value
	if err := f.tr.apply(&p); err != nil {
		a.showNotice("Injected connection", err.Error())
		return
	}
	token := f.pass.Text()
	id := a.connect.sel
	a.setFlash("Checking Injected token…")
	go func() {
		summary, err := injected.CheckToken(p, token)
		a.update(func() {
			if !a.connect.open || a.connect.sel != id || f.kind != 4 || f.target() != p.Address || f.pass.Text() != token {
				return
			}
			if err != nil {
				a.showNotice("Injected connection", err.Error())
				return
			}
			a.showNotice("Injected token verified", summary)
		})
	}()
}
