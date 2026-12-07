package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/injected"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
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
			list.AddItem(network.Name, fmt.Sprintf("%s:%d · %s", network.Host, network.Port, network.Nickname), 0, func() {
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
					id := networks[index].ID
					go func() {
						err := manager.DeleteNetwork(context.Background(), id)
						a.post(func() {
							if err != nil {
								a.message(err.Error())
								return
							}
							a.message("Injected network deleted")
							a.dismiss()
						})
					}()
				}
				return nil
			}
		}
		return event
	})
	list.SetDoneFunc(a.dismiss)
	setItems()
	a.listModal("Injected networks · a add · Enter/e edit · d delete · c connect · x disconnect · R reconnect · r refresh", list, 8)
	refresh()
}

func (a *app) injectedNetworkEditor(root *network, manager injected.NetworkManager, existing *injected.Network, done func()) {
	n := injected.Network{Port: 6697, SSL: true, AutoConnect: true, FloodProtection: injected.FloodProtection{Enabled: true, BurstCount: 4, BurstInterval: 1500}}
	if existing != nil {
		n = *existing
	}
	name := tview.NewInputField().SetLabel("Name ").SetText(n.Name)
	host := tview.NewInputField().SetLabel("Host ").SetText(n.Host)
	port := tview.NewInputField().SetLabel("Port ").SetText(strconv.Itoa(n.Port))
	nick := tview.NewInputField().SetLabel("Nickname ").SetText(n.Nickname)
	user := tview.NewInputField().SetLabel("Username ").SetText(n.Username)
	password := tview.NewInputField().SetLabel("Password ").SetMaskCharacter('*')
	saslUser := tview.NewInputField().SetLabel("SASL username ").SetText(n.SASLUsername)
	saslPassword := tview.NewInputField().SetLabel("SASL password ").SetMaskCharacter('*')
	ssl := tview.NewCheckbox().SetLabel("Enable TLS ").SetChecked(n.SSL)
	auto := tview.NewCheckbox().SetLabel("Connect automatically ").SetChecked(n.AutoConnect)
	form := tview.NewForm()
	for _, item := range []tview.FormItem{name, host, port, nick, user, password, saslUser, saslPassword, ssl, auto} {
		form.AddFormItem(item)
	}
	form.AddTextView("Stored secrets", "Changing the host, port or TLS settings may clear stored passwords and perform commands.", 60, 2, false, false)
	form.AddButton("Save", func() {
		portNumber, err := strconv.Atoi(strings.TrimSpace(port.GetText()))
		if err != nil {
			a.message("Port must be a number")
			return
		}
		n.Name, n.Host, n.Port, n.Nickname = strings.TrimSpace(name.GetText()), strings.TrimSpace(host.GetText()), portNumber, strings.TrimSpace(nick.GetText())
		n.Username, n.SASLUsername = strings.TrimSpace(user.GetText()), strings.TrimSpace(saslUser.GetText())
		n.SSL, n.AutoConnect = ssl.IsChecked(), auto.IsChecked()
		if password.GetText() != "" {
			n.Password = password.GetText()
		}
		if saslPassword.GetText() != "" {
			n.SASLPassword = saslPassword.GetText()
		}
		go func(network injected.Network) {
			err := manager.SaveNetwork(context.Background(), network)
			a.post(func() {
				if err != nil {
					a.message(err.Error())
					return
				}
				a.dismiss()
				a.message("Injected network saved")
			})
		}(n)
	})
	form.AddButton("Cancel", func() { a.dismiss() })
	a.modal("Injected network", form)
	_ = done
}
