package tui

import (
	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
)

func (a *app) weeChatSettings(n *network) {
	if n == nil || !core.IsWeeChatBackend(n.profile.Backend) {
		a.message("Select a WeeChat connection first")
		return
	}
	prev := n.profile.WeeChat
	next := prev
	form := tview.NewForm()
	for _, t := range next.Toggles() {
		form.AddCheckbox(t.Label, *t.Value, func(value bool) { *t.Value = value })
	}
	form.AddButton("Save locally", func() {
		if a.persist {
			if err := core.SaveWeeChatPreferences(n.profile.ID, prev, next); err != nil {
				a.message(err.Error())
				return
			}
		}
		if !next.StructuredFSet {
			a.restoreFSet(n)
		}
		n.profile.WeeChat = next
		a.chatCache = nil
		if next.FollowClock && !prev.FollowClock {
			relay.RequestClock(n.relay)
		}
		for _, profiles := range [][]core.Profile{a.profiles, a.profileBase} {
			if p := baseProfile(profiles, n.profile.ID); p != nil {
				p.WeeChat = next
			}
		}
		a.dismiss()
		a.render()
	}).AddButton("Manage", func() { a.dismiss(); a.weeChatManage(n, "") }).AddButton("Remote options", func() { a.dismiss(); a.weeChatOptions(n) }).AddButton("Cancel", a.dismiss).SetCancelFunc(a.dismiss)
	a.modal("WeeChat · local profile", form)
}

func (a *app) weeChatOptions(n *network) {
	list := tview.NewList().ShowSecondaryText(false)
	list.AddItem("Browse all options", "", 0, func() { a.dismiss(); a.optionTable(n, "") })
	for _, group := range relay.OptionGroups {
		list.AddItem(group.Title, "", 0, func() { a.dismiss(); a.weeChatOptionGroup(n, group.Title, group.Names) })
	}
	a.listModal("WeeChat remote options", list, 4)
}
func (a *app) weeChatOptionGroup(n *network, title string, names []string) {
	s, id, gen := n.relay, n.remote["core.weechat"], n.generation
	if s == nil || id <= 0 {
		a.message("Wait for the WeeChat core buffer")
		return
	}
	list := tview.NewList().ShowSecondaryText(false)
	for _, name := range names {
		label := name
		if !relay.OptionsAvailable(s) {
			label = "Show /set " + name
		}
		list.AddItem(label, "", 0, func() {
			a.dismiss()
			if n.generation != gen || n.relay != s {
				return
			}
			if !relay.OptionsAvailable(s) {
				a.selectBuffer(selection{n, "core.weechat"})
				a.sendRelayInput(n, "core.weechat", "/set "+name, true)
				return
			}
			selected := a.selected
			a.message("Reading " + name + "…")
			go func() {
				option, err := relay.FetchOption(s, name)
				a.post(func() {
					if n.generation != gen || n.relay != s || a.selected != selected || a.pages.HasPage("dialog") {
						return
					}
					if err != nil {
						a.message(err.Error())
						return
					}
					value := option.Text()
					form := tview.NewForm()
					if on, ok := option.Value.(bool); ok {
						form.AddCheckbox("Enabled", on, func(v bool) {
							value = "off"
							if v {
								value = "on"
							}
						})
					} else {
						form.AddInputField("Value", value, 40, nil, func(text string) { value = text })
					}
					form.AddButton("Apply for all clients", func() {
						a.dismiss()
						if n.generation != gen || n.relay != s {
							a.message("Connection changed. Reopen this option.")
							return
						}
						input := value
						go func() {
							err := relay.SetOption(s, id, option, input)
							a.post(func() {
								if n.generation != gen || n.relay != s {
									return
								}
								if err != nil {
									a.message(err.Error())
									return
								}
								a.message("Verified " + name + " in WeeChat")
							})
						}()
					}).AddButton("Cancel", a.dismiss).SetCancelFunc(a.dismiss)
					a.modal("WeeChat · "+name, form)
				})
			}()
		})
	}
	a.listModal(title, list, 4)
}

func (a *app) weeChatNetworks(n *network) {
	s, gen := n.relay, n.generation
	if s == nil || n.remote["core.weechat"] <= 0 {
		a.message("Wait for the WeeChat core buffer")
		return
	}
	send := func(cmd string) {
		a.dismiss()
		if n.generation != gen || n.relay != s {
			a.message("Connection changed. Reopen the server list.")
			return
		}
		a.selectBuffer(selection{n, "core.weechat"})
		a.sendRelayInput(n, "core.weechat", cmd, true)
	}
	list := tview.NewList().ShowSecondaryText(false)
	list.AddItem("Show /server list", "", 0, func() { send("/server list") })
	list.AddItem("Edit networks and away status…", "", 0, func() { a.dismiss(); a.weeChatManage(n, "Networks") })
	var buffers []relay.Buffer
	for _, b := range n.metadata {
		buffers = append(buffers, b)
	}
	for _, server := range append(relay.ServerNames(buffers), "") {
		label := server
		if label == "" {
			label = "Other server…"
		}
		list.AddItem(label, "", 0, func() {
			a.dismiss()
			name := server
			form := tview.NewForm().AddInputField("Server", name, 32, nil, func(text string) { name = text })
			for _, action := range []string{"connect", "reconnect", "disconnect"} {
				form.AddButton(action, func() {
					cmd, err := relay.ServerCommand(action, name)
					if err != nil {
						a.message(err.Error())
						return
					}
					send(cmd)
				})
			}
			form.AddButton("Cancel", a.dismiss).SetCancelFunc(a.dismiss)
			a.modal("WeeChat server · affects all clients", form)
		})
	}
	a.listModal("WeeChat servers", list, 4)
}

func (a *app) weeChatClock() string {
	if n := a.selected.n; n != nil && n.profile.WeeChat.FollowClock {
		return n.weeChatClock
	}
	return ""
}

func (a *app) refreshWeeChatUnread(s selection) {
	n := s.n
	if n == nil || n.relay == nil || !core.IsWeeChatBackend(n.profile.Backend) {
		return
	}
	id, client, gen := n.remote[s.name], n.relay, n.generation
	if id <= 0 {
		return
	}
	b := n.state.Buffer(s.name)
	n.windows.Retry(id)
	if n.windows.Queue(id, relay.SelectedWindow) {
		return
	}
	if n.profile.WeeChat.LocalReads {
		return
	}
	if n.loadingUnread[id] == b {
		return
	}
	if !b.NeedsRelayLines() {
		delete(n.loadingUnread, id)
		return
	}
	if n.loadingUnread == nil {
		n.loadingUnread = map[relay.ID]*core.Buffer{}
	}
	n.loadingUnread[id] = b
	go func() {
		lines, err := relay.HotlistLines(client, id)
		a.post(func() {
			if n.generation != gen || n.relay != client || n.loadingUnread[id] != b {
				return
			}
			delete(n.loadingUnread, id)
			if n.remote[s.name] != id || n.state.Buffer(s.name) != b {
				return
			}
			if err != nil {
				n.loadingUnread[id] = nil // Block automatic read until the next selection retries.
				a.message("Could not load unread WeeChat lines. Select the channel to retry. " + err.Error())
				return
			}
			if !b.MergeHotlistLines(lines, func(l relay.Line) core.Entry {
				return relayEntryWithHighlights(l, true, n.ownNick(s.name), a.relayWords(n))
			}) {
				n.loadingUnread[id] = nil
				a.message("WeeChat reported activity but returned no visible lines.")
				return
			}
			if a.selected == s {
				a.view(s).Divider = ""
			}
			a.render()
		})
	}()
}

func (a *app) weeChatManage(n *network, group string) {
	if n == nil || n.relay == nil || !core.IsWeeChatBackend(n.profile.Backend) {
		a.message("Connect to WeeChat first")
		return
	}
	target := a.selected.name
	if a.selected.n != n || n.remote[target] <= 0 {
		target = "core.weechat"
	}
	s, id, gen := n.relay, n.remote[target], n.generation
	if id <= 0 {
		a.message("Wait for the WeeChat buffer list")
		return
	}
	meta := n.metadata[target]
	selected := a.selected
	actions := relay.RemoteActions(meta)
	list := tview.NewList().ShowSecondaryText(false)
	if group == "" {
		for _, g := range relay.ActionGroups(actions) {
			list.AddItem(g, "", 0, func() {
				a.dismiss()
				if n.generation != gen || n.relay != s || n.remote[target] != id || a.selected != selected {
					a.message("Target changed. Reopen Manage.")
					return
				}
				a.weeChatManage(n, g)
			})
		}
		a.listModal("Manage WeeChat"+relay.BufferSummary(meta), list, 4)
		return
	}
	for _, action := range actions {
		if action.Group != group {
			continue
		}
		list.AddItem(action.Label, "", 0, func() {
			a.dismiss()
			form := tview.NewForm()
			values := make([]string, len(action.Fields))
			for i, field := range action.Fields {
				if field == "Server" && action.Label != "Add TLS server" {
					values[i] = meta.Local["server"]
				}
				input := tview.NewInputField().SetLabel(field + " ").SetText(values[i]).SetChangedFunc(func(v string) { values[i] = v })
				if action.Secret(i) {
					input.SetMaskCharacter('•')
				}
				form.AddFormItem(input)
			}
			form.AddButton("Cancel", a.dismiss).AddButton("Send to WeeChat", func() {
				if a.selected != selected || n.generation != gen || n.relay != s || n.remote[target] != id {
					a.dismiss()
					a.message("Connection or buffer changed. Reopen this action.")
					return
				}
				cmd, err := action.Command(values)
				if err != nil {
					form.SetTitle(" " + err.Error() + " ")
					return
				}
				a.dismiss()
				go func() {
					verified, err := relay.ExecuteAction(s, id, cmd)
					a.post(func() {
						if n.generation != gen || n.relay != s {
							return
						}
						if err != nil {
							a.message(err.Error())
							return
						}
						if verified {
							a.message("Verified in WeeChat · " + action.Label)
						} else {
							a.message("Sent to WeeChat · " + action.Label)
						}
					})
				}()
			}).SetCancelFunc(a.dismiss)
			a.modal(action.Label+" · "+tview.Escape(target)+" · shared", form)
		})
	}
	a.listModal("WeeChat · "+group+relay.BufferSummary(meta), list, 4)
}
