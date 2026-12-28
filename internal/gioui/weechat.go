//go:build cgo && !ci

package gioui

import (
	"gioui.org/widget"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
)

func (a *App) weeChatRoot(n *network) *network {
	if n != nil && n.Parent != nil {
		return a.netOf(n.Parent)
	}
	return n
}
func (a *App) weeChatSettings(n *network) {
	root := a.weeChatRoot(n)
	if root == nil || !core.IsWeeChatBackend(root.Profile.Backend) {
		a.localNotice("Select a WeeChat connection first.")
		return
	}
	prev := root.Profile.WeeChat
	next := prev
	d := &dialogState{title: "WeeChat · " + root.Label(), paras: []string{"Preferences apply to this Irkki profile. Remote options affect all clients."}, scrollRows: true}
	toggles := next.Toggles()
	for _, t := range toggles {
		d.rows = append(d.rows, &dlgRow{text: t.Label, check: &widget.Bool{Value: *t.Value}})
	}
	d.actions = []*dlgAction{{label: "Cancel", run: a.closeDialog}, {label: "Manage…", disabled: root.Relay == nil, run: func() { a.closeDialog(); a.weeChatManage(n, "") }}, {label: "Remote options…", disabled: root.Relay == nil, run: func() { a.closeDialog(); a.weeChatOptions(root) }}, {label: "Save locally", primary: true, run: func() {
		for i, t := range toggles {
			*t.Value = d.rows[i].check.Value
		}
		if a.mgr.Persist {
			if err := core.SaveWeeChatPreferences(root.ID, prev, next); err != nil {
				d.err = err.Error()
				return
			}
		}
		root.Profile.WeeChat = next
		if next.FollowClock && !prev.FollowClock {
			relay.RequestClock(root.Relay)
		}
		if root.saved != nil {
			root.saved.WeeChat = next
		}
		for _, child := range a.mgr.Children(root.Network) {
			child.Profile.WeeChat = next
		}
		a.closeDialog()
	}}}
	a.openDialog(d)
}
func (a *App) weeChatOptions(root *network) {
	items := []menuItem{{label: "Browse all options", run: func() { a.optionTable(root, "") }}}
	for _, group := range relay.OptionGroups {
		items = append(items, menuItem{label: group.Title, run: func() { a.weeChatOptionGroup(root, group.Title, group.Names) }})
	}
	a.openMenu("WeeChat remote options", items)
}
func (a *App) weeChatOptionGroup(root *network, title string, names []string) {
	s, id, gen := root.Relay, root.WeeChatBufferID("Server"), root.Gen
	if s == nil || id <= 0 {
		a.localNotice("Wait for the WeeChat core buffer.")
		return
	}
	var items []menuItem
	for _, name := range names {
		label := name
		if !relay.OptionsAvailable(s) {
			label = "Show /set " + name
		}
		items = append(items, menuItem{label: label, run: func() {
			if root.Gen != gen || root.Relay != s {
				return
			}
			if !relay.OptionsAvailable(s) {
				a.selectBuffer(root, "Server")
				a.weeChatSend(root, "/set "+name)
				return
			}
			d := &dialogState{title: name, paras: []string{"Reading from WeeChat…"}}
			a.openDialog(d)
			go func() {
				option, err := relay.FetchOption(s, name)
				a.update(func() {
					if a.dlg != d {
						return
					}
					if root.Gen != gen || root.Relay != s {
						a.closeDialog()
						return
					}
					if err != nil {
						d.err = err.Error()
						d.paras = nil
						return
					}
					row := textRow("Value", option.Text(), false, option.Text())
					d.paras = []string{option.Description, "Changes this WeeChat instance for all connected clients."}
					if on, ok := option.Value.(bool); ok {
						row = &dlgRow{text: "Enabled", check: &widget.Bool{Value: on}}
					}
					d.rows = []*dlgRow{row}
					apply := &dlgAction{label: "Apply in WeeChat", primary: true}
					apply.run = func() {
						if root.Gen != gen || root.Relay != s {
							d.err = "Connection changed. Reopen this option."
							return
						}
						value := "off"
						if row.check == nil {
							value = row.ed.Text()
						} else if row.check.Value {
							value = "on"
						}
						apply.disabled = true
						go func() {
							err := relay.SetOption(s, id, option, value)
							a.update(func() {
								if a.dlg != d {
									return
								}
								apply.disabled = false
								if err != nil {
									d.err = err.Error()
									return
								}
								a.closeDialog()
								a.localNotice("Verified " + name + " in WeeChat.")
							})
						}()
					}
					d.actions = []*dlgAction{{label: "Cancel", run: a.closeDialog}, apply}
					a.openDialog(d)
				})
			}()
		}})
	}
	a.openMenu(title, items)
}
func (a *App) weeChatSend(root *network, cmd string) {
	s, id, gen := root.Relay, root.WeeChatBufferID("Server"), root.Gen
	if s == nil || id <= 0 {
		a.localNotice("Wait for the WeeChat core buffer.")
		return
	}
	go func() {
		err := s.Input(id, cmd)
		a.update(func() {
			if root.Gen != gen || root.Relay != s {
				return
			}
			if err != nil {
				a.localNotice(err.Error())
				return
			}
			a.localNotice("Sent to WeeChat · " + cmd)
		})
	}()
}
func (a *App) weeChatNetworks(n *network) {
	root := a.weeChatRoot(n)
	if root == nil || root.Relay == nil {
		a.localNotice("Connect to WeeChat first.")
		return
	}
	gen := root.Gen
	var items []menuItem
	items = append(items, menuItem{label: "Show /server list", run: func() {
		if root.Gen == gen {
			a.selectBuffer(root, "Server")
			a.weeChatSend(root, "/server list")
		}
	}})
	items = append(items, menuItem{label: "Edit networks and away status…", run: func() { a.weeChatManage(n, "Networks") }})
	for _, server := range append(root.WeeChatServers(), "") {
		label := server
		if label == "" {
			label = "Other server…"
		}
		items = append(items, menuItem{label: label, run: func() {
			name := textRow("Server", "WeeChat server name", false, server)
			d := &dialogState{title: "Manage WeeChat server", paras: []string{"This changes the IRC connection for everyone using this WeeChat instance."}, rows: []*dlgRow{name}}
			d.actions = []*dlgAction{{label: "Cancel", run: a.closeDialog}}
			for _, action := range []string{"connect", "reconnect", "disconnect"} {
				d.actions = append(d.actions, &dlgAction{label: action, run: func() {
					if root.Gen != gen {
						d.err = "Connection changed. Reopen the server list."
						return
					}
					cmd, err := relay.ServerCommand(action, name.ed.Text())
					if err != nil {
						d.err = err.Error()
						return
					}
					a.closeDialog()
					a.weeChatSend(root, cmd)
				}})
			}
			a.openDialog(d)
		}})
	}
	a.openMenu("WeeChat servers · "+root.Label(), items)
}

func (a *App) weeChatManage(n *network, group string) {
	root := a.weeChatRoot(n)
	if root == nil || root.Relay == nil || !core.IsWeeChatBackend(root.Profile.Backend) {
		a.localNotice("Connect to WeeChat first.")
		return
	}
	target := a.sel.name
	if a.sel.net != n {
		n = root
		target = "Server"
	}
	meta := n.WeeChatMetadata(target)
	if meta.ID <= 0 {
		n = root
		target = "Server"
		meta = root.WeeChatMetadata(target)
	}
	if meta.ID <= 0 {
		a.localNotice("Wait for the WeeChat buffer list.")
		return
	}
	selected := a.sel
	actions := relay.RemoteActions(meta)
	s, gen := root.Relay, root.Gen
	var items []menuItem
	if group == "" {
		for _, g := range relay.ActionGroups(actions) {
			items = append(items, menuItem{label: g, run: func() {
				if root.Gen != gen || root.Relay != s || n.WeeChatBufferID(target) != meta.ID || a.sel != selected {
					a.localNotice("Target changed. Reopen Manage.")
					return
				}
				a.weeChatManage(n, g)
			}})
		}
		a.openMenu("Manage WeeChat · "+meta.Name+relay.BufferSummary(meta), items)
		return
	}
	for _, action := range actions {
		if action.Group != group {
			continue
		}
		items = append(items, menuItem{label: action.Label, run: func() {
			d := &dialogState{title: action.Label, paras: []string{"WeeChat · " + meta.Name, "This command affects the shared WeeChat session."}}
			for i, field := range action.Fields {
				value := ""
				if field == "Server" && action.Label != "Add TLS server" {
					value = meta.Local["server"]
				}
				d.rows = append(d.rows, textRow(field, field, action.Secret(i), value))
			}
			d.actions = []*dlgAction{{label: "Cancel", run: a.closeDialog}, {label: "Send to WeeChat", primary: true, run: func() {
				if a.sel != selected || root.Gen != gen || root.Relay != s || n.WeeChatBufferID(target) != meta.ID {
					d.err = "Connection or buffer changed. Reopen this action."
					return
				}
				values := make([]string, len(d.rows))
				for i, row := range d.rows {
					values[i] = row.ed.Text()
				}
				cmd, err := action.Command(values)
				if err != nil {
					d.err = err.Error()
					return
				}
				a.closeDialog()
				go func() {
					verified, err := relay.ExecuteAction(s, meta.ID, cmd)
					a.update(func() {
						if root.Gen != gen || root.Relay != s {
							return
						}
						if err != nil {
							a.localNotice(err.Error())
							return
						}
						if verified {
							a.localNotice("Verified in WeeChat · " + action.Label)
						} else {
							a.localNotice("Sent to WeeChat · " + action.Label)
						}
					})
				}()
			}}}
			a.openDialog(d)
		}})
	}
	a.openMenu("WeeChat · "+group+relay.BufferSummary(meta), items)
}

// Capture the clicked buffer when the context menu opens. It need not be
// selected, and a reconnect can reuse the same numeric buffer ID.
func (a *App) weeChatNotifyMenu(n *network, name string) menuItem {
	root := a.weeChatRoot(n)
	s, gen, id := root.Relay, root.Gen, n.WeeChatBufferID(name)
	valid := func() bool {
		return s != nil && root.Gen == gen && root.Relay == s && n.WeeChatBufferID(name) == id
	}
	changed := func() {
		a.showNotice("WeeChat notifications", "The connection or buffer changed. Reopen the channel menu.")
	}
	set := func(level, label string) {
		if !valid() {
			changed()
			return
		}
		if n.WeeChatMetadata(name).Notify == level {
			return
		}
		go func() {
			verified, err := relay.ExecuteAction(s, id, "/buffer notify "+level)
			a.update(func() {
				if !valid() {
					return
				}
				if err != nil {
					a.showNotice("WeeChat notifications · "+name, err.Error())
				} else if !verified {
					n.Notice(name, "Sent to WeeChat · Notifications · "+label)
				}
			})
		}()
	}
	return menuItem{label: "WeeChat notifications…", run: func() {
		if !valid() {
			changed()
			return
		}
		current := n.WeeChatMetadata(name).Notify
		var items []menuItem
		for _, choice := range []struct{ level, label string }{
			{"all", "All activity"},
			{"message", "Messages and highlights"},
			{"highlight", "Highlights and PMs"},
			{"none", "Mute"},
			{"reset", "Reset to default"},
		} {
			label := choice.label
			if current == choice.level {
				label = "✓ " + label
			}
			items = append(items, menuItem{label: label, rule: choice.level == "reset", run: func() {
				set(choice.level, choice.label)
			}})
		}
		a.openPopup("WeeChat notifications · "+name, items)
	}}
}
