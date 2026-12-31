package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/injected"
)

func (a *app) injectedRoot(n *network) *network {
	if n == nil {
		return nil
	}
	if n.profile.ParentID == "" {
		return n
	}
	for _, candidate := range a.networks {
		if candidate.profile.ID == n.profile.ParentID {
			return candidate
		}
	}
	return n
}

func (a *app) injectedNetworksDialog(n *network) {
	root := a.injectedRoot(n)
	if root == nil || !core.IsInjectedBackend(root.profile.Backend) || root.relay == nil {
		a.message("Select a connected Injected account")
		return
	}
	manager, ok := root.relay.(injected.NetworkManager)
	if !ok {
		a.message("This Injected session does not support network management")
		return
	}
	networks := []injected.Network{}
	list := tview.NewList().ShowSecondaryText(true)
	list.SetBorder(true).SetTitle(" Injected networks ")
	setItems := func() {
		list.Clear()
		for _, network := range networks {
			network := network
			label := network.Name
			if network.State.Status != "" {
				label += " · " + network.State.Status
			}
			list.AddItem(tview.Escape(clean(label)), tview.Escape(clean(fmt.Sprintf("%s:%d · %s", network.Host, network.Port, network.Details()))), 0, func() {
				if gate, ok := manager.(interface{ APIScopeAllowed(string) bool }); !ok || gate.APIScopeAllowed("manage") {
					a.injectedNetworkEditor(root, manager, &network, func() { a.injectedNetworksDialog(root) })
				}
			})
		}
		if len(networks) == 0 {
			list.AddItem("No Injected networks", "Press a to add one", 0, nil)
		}
	}
	refresh := func() {
		go func() {
			loaded, err := manager.ListNetworks(context.Background())
			a.post(func() {
				if err != nil {
					a.message(err.Error())
					return
				}
				networks = loaded
				setItems()
			})
		}()
	}
	list.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyRune:
			if event.Rune() == 'i' {
				if info, ok := manager.(interface{ AccountSummary() string }); ok {
					back := func() { a.dismiss(); a.injectedNetworksDialog(root) }
					form := tview.NewForm()
					form.AddTextView("Account", tview.Escape(clean(info.AccountSummary())), 55, 6, true, false)
					form.AddTextView("Access", "Read loads chat. Send allows messages and shared read markers. Manage changes networks.", 55, 3, true, false)
					form.AddButton("Back", back).SetCancelFunc(back)
					a.modal("Injected account", form)
				}
				return nil
			}
			if gate, ok := manager.(interface{ APIScopeAllowed(string) bool }); ok && !gate.APIScopeAllowed("manage") && event.Rune() != 'r' {
				a.message("Injected API token needs manage access to change networks")
				return nil
			}
			switch event.Rune() {
			case 'a', 'A':
				a.injectedNetworkEditor(root, manager, nil, func() { a.injectedNetworksDialog(root) })
				return nil
			case 'e', 'E':
				index := list.GetCurrentItem()
				if index >= 0 && index < len(networks) {
					network := networks[index]
					if gate, ok := manager.(interface{ APIScopeAllowed(string) bool }); !ok || gate.APIScopeAllowed("manage") {
						a.injectedNetworkEditor(root, manager, &network, func() { a.injectedNetworksDialog(root) })
					}
				}
				return nil
			case 'r':
				refresh()
				return nil
			case 'c', 'C':
				index := list.GetCurrentItem()
				if index >= 0 && index < len(networks) {
					id := networks[index].ID
					go func() {
						err := manager.ConnectNetwork(context.Background(), id)
						a.post(func() {
							if err != nil {
								a.message(err.Error())
							} else {
								a.message("Injected network connect requested")
							}
						})
					}()
				}
				return nil
			case 'x', 'X':
				index := list.GetCurrentItem()
				if index >= 0 && index < len(networks) {
					id := networks[index].ID
					go func() {
						err := manager.DisconnectNetwork(context.Background(), id)
						a.post(func() {
							if err != nil {
								a.message(err.Error())
							} else {
								a.message("Injected network disconnect requested")
							}
						})
					}()
				}
				return nil
			case 'R':
				index := list.GetCurrentItem()
				if index >= 0 && index < len(networks) {
					id := networks[index].ID
					go func() {
						err := manager.ReconnectNetwork(context.Background(), id)
						a.post(func() {
							if err != nil {
								a.message(err.Error())
							} else {
								a.message("Injected network reconnect requested")
							}
						})
					}()
				}
				return nil
			case 'd', 'D':
				index := list.GetCurrentItem()
				if index >= 0 && index < len(networks) {
					a.confirmDeleteInjected(root, manager, networks[index])
				}
				return nil
			}
		}
		return event
	})
	list.SetDoneFunc(a.dismiss)
	setItems()
	a.listModal("Injected networks · i account · a add · Enter/e edit · d delete · c connect · x disconnect · R reconnect · r refresh", list, 8)
	refresh()
}

// confirmDeleteInjected asks before deleting a network from the account, and
// goes back to the list either way.
func (a *app) confirmDeleteInjected(root *network, manager injected.NetworkManager, n injected.Network) {
	if n.Bouncer {
		a.message(injected.ErrManagedZNC.Error())
		return
	}
	name := n.Name
	if name == "" {
		name = n.Host
	}
	back := func() {
		a.dismiss()
		a.injectedNetworksDialog(root)
	}
	var form *tview.Form
	var open func() bool
	remove := func() {
		go func() {
			err := manager.DeleteNetwork(context.Background(), n.ID)
			a.post(func() {
				if open() {
					back()
				}
				if err != nil {
					a.message(err.Error())
					return
				}
				a.message("Injected network deleted")
			})
		}()
	}
	// Once only: the form stays up until Injected answers.
	asked := false
	confirm := func() {
		if !asked {
			asked = true
			remove()
		}
	}
	form = tview.NewForm()
	form.AddTextView("", tview.Escape(clean("Delete "+name+" from your Injected account? Injected disconnects from it and deletes its settings for every client. This cannot be undone. (y/n)")), 58, 4, true, false)
	form.AddButton("Cancel", back).AddButton("Delete", confirm).SetCancelFunc(back)
	form.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Rune() {
		case 'y', 'Y':
			confirm()
			return nil
		case 'n', 'N':
			back()
			return nil
		}
		return event
	})
	a.modal("Delete Injected network", form)
	// The text is not something to focus: start on Cancel.
	form.SetFocus(form.GetFormItemCount())
	a.ui.SetFocus(form)
	open = a.dialogOpen()
}

// dialogOpen returns a check for whether the dialog open now still is, so an
// answer that arrives late does not close whatever the user opened since.
func (a *app) dialogOpen() func() bool {
	_, opened := a.pages.GetFrontPage()
	return func() bool {
		_, front := a.pages.GetFrontPage()
		return front == opened
	}
}

func (a *app) injectedNetworkEditor(root *network, manager injected.NetworkManager, existing *injected.Network, done func()) {
	n := injected.Network{Port: 6697, SSL: true, AutoConnect: true, FloodProtection: injected.DefaultFlood()}
	if existing != nil {
		n = *existing
	}
	name := tview.NewInputField().SetLabel("Name ").SetText(n.Name)
	host := tview.NewInputField().SetLabel("Host ").SetText(n.Host)
	port := tview.NewInputField().SetLabel("Port ").SetText(strconv.Itoa(n.Port))
	nick := tview.NewInputField().SetLabel("Nickname ").SetText(n.Nickname)
	user := tview.NewInputField().SetLabel("Username ").SetText(n.Username)
	real := tview.NewInputField().SetLabel("Real name ").SetText(n.Realname)
	invalid := tview.NewCheckbox().SetLabel("Accept invalid certificates ").SetChecked(n.AcceptInvalidCert)
	join := tview.NewInputField().SetLabel("Auto-join ").SetText(strings.Join(n.AutoJoinChannels, ", "))
	perform := tview.NewTextArea().SetLabel("Perform ").SetSize(3, 0)
	clear := tview.NewCheckbox().SetLabel("Remove stored commands ")
	password := tview.NewInputField().SetLabel("Password ").SetMaskCharacter('*')
	saslUser := tview.NewInputField().SetLabel("SASL username ").SetText(n.SASLUsername)
	saslPassword := tview.NewInputField().SetLabel("SASL password ").SetMaskCharacter('*')
	ssl := tview.NewCheckbox().SetLabel("Enable TLS ").SetChecked(n.SSL)
	auto := tview.NewCheckbox().SetLabel("Connect automatically ").SetChecked(n.AutoConnect)
	form := tview.NewForm()
	for _, item := range []tview.FormItem{name, host, port, nick, user, real, password, saslUser, saslPassword, ssl, invalid, auto, join, perform} {
		form.AddFormItem(item)
	}
	keep := tview.NewCheckbox().SetLabel("Reclaim nickname ").SetChecked(n.KeepNick)
	flood := tview.NewCheckbox().SetLabel("Flood protection ").SetChecked(n.FloodProtection.Enabled)
	count, ms := n.FloodProtection.Fields()
	burst := tview.NewInputField().SetLabel("Burst count ").SetText(count)
	interval := tview.NewInputField().SetLabel("Burst interval (ms) ").SetText(ms)
	form.AddFormItem(keep).AddFormItem(flood).AddFormItem(burst).AddFormItem(interval).SetItemPadding(0)
	if n.PerformCommandCount > 0 {
		form.AddFormItem(clear)
	}
	form.AddTextView("", "Perform takes one command per line. Blank keeps stored commands.", 58, 2, false, false)
	if existing != nil {
		form.AddTextView("", injected.DestinationWarning, 58, 3, false, false)
	}
	if root.profile.PublicOnly {
		form.AddTextView("", "A relay guest chose this address", 58, 1, false, false)
		form.AddTextView("", "Sent to "+tview.Escape(core.ShortAddress(root.profile.Address, 50)), 58, 1, false, false)
	}
	var open func() bool
	form.AddButton("Save", func() {
		portNumber, err := strconv.Atoi(strings.TrimSpace(port.GetText()))
		if err != nil {
			a.message("Port must be a number")
			return
		}
		n.KeepNick = keep.IsChecked()
		if flood.IsChecked() != n.FloodProtection.Enabled || burst.GetText() != count || interval.GetText() != ms {
			settings, err := injected.ParseFlood(flood.IsChecked(), burst.GetText(), interval.GetText())
			if err != nil {
				a.message(err.Error())
				return
			}
			n.FloodProtection = settings
		}
		n.Name, n.Host, n.Port, n.Nickname = strings.TrimSpace(name.GetText()), strings.TrimSpace(host.GetText()), portNumber, strings.TrimSpace(nick.GetText())
		n.Username, n.SASLUsername = strings.TrimSpace(user.GetText()), strings.TrimSpace(saslUser.GetText())
		n.SSL, n.AutoConnect = ssl.IsChecked(), auto.IsChecked()
		n.Realname, n.AcceptInvalidCert = strings.TrimSpace(real.GetText()), invalid.IsChecked()
		n.SetStartup(join.GetText(), perform.GetText(), clear.IsChecked())
		n.Password, n.SASLPassword = password.GetText(), saslPassword.GetText()
		go func(network injected.Network) {
			err := manager.SaveNetwork(context.Background(), network)
			a.post(func() {
				if err != nil {
					a.message(err.Error())
					return
				}
				if open() {
					// Back to the list, which reads it again.
					a.dismiss()
					done()
				}
				a.message("Injected network saved")
			})
		}(n)
	})
	form.AddButton("Cancel", func() { a.dismiss() })
	a.modal("Injected network", form)
	open = a.dialogOpen()
}

func (a *app) injectedReadOnly() bool {
	n := a.selected.n
	if n == nil || !core.IsInjectedBackend(n.profile.Backend) {
		return false
	}
	gate, ok := a.injectedRoot(n).relay.(interface{ APIScopeAllowed(string) bool })
	return ok && !gate.APIScopeAllowed("send")
}
