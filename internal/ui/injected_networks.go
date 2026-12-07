package ui

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/injected"
)

// connectionRoot is the account connection that owns a discovered network.
func (v *view) connectionRoot() *view {
	if v.relayOwner != nil {
		return v.relayOwner
	}
	if v.bouncerParent != nil {
		return v.bouncerParent
	}
	if v.workspace != nil && v.profile.ParentID != "" {
		for _, network := range v.workspace.networks {
			if network.view.profile.ID == v.profile.ParentID {
				return network.view
			}
		}
	}
	return v
}

func (v *view) injectedRoot() (*view, injected.NetworkManager, bool) {
	root := v.connectionRoot()
	if root.relayState == nil || root.relayState.session == nil {
		return root, nil, false
	}
	manager, ok := root.relayState.session.(injected.NetworkManager)
	return root, manager, ok
}

func (v *view) manageInjectedNetworks() {
	root, manager, ok := v.injectedRoot()
	if !ok || !core.IsInjectedBackend(root.profile.Backend) {
		dialog.ShowInformation("Injected networks", "Connect to an Injected account first.", v.w)
		return
	}

	networks := []injected.Network{}
	selected := -1
	var d dialog.Dialog
	list := widget.NewList(
		func() int { return len(networks) },
		func() fyne.CanvasObject { return widget.NewLabel("") },
		func(item widget.ListItemID, obj fyne.CanvasObject) {
			label := obj.(*widget.Label)
			if item >= len(networks) {
				label.SetText("")
				return
			}
			n := networks[item]
			label.SetText(fmt.Sprintf("%s  —  %s:%d", n.Name, n.Host, n.Port))
		},
	)
	list.OnSelected = func(item widget.ListItemID) { selected = item }

	refresh := func() {
		go func() {
			loaded, err := manager.ListNetworks(context.Background())
			fyne.Do(func() {
				if err != nil {
					dialog.ShowError(err, root.w)
					return
				}
				networks = loaded
				selected = -1
				list.Refresh()
				if d != nil {
					fitNetworkDialog(d, root.w, len(networks), 700)
				}
			})
		}()
	}

	openEditor := func(existing *injected.Network) {
		var n injected.Network
		if existing != nil {
			n = *existing
			n.AutoJoinChannels = append([]string(nil), existing.AutoJoinChannels...)
			n.PerformCommands = append([]string(nil), existing.PerformCommands...)
		}
		if n.ID == "" {
			n.Port = 6697
			n.SSL = true
			n.AutoConnect = true
			n.FloodProtection = injected.FloodProtection{Enabled: true, BurstCount: 4, BurstInterval: 1500}
		}
		name := widget.NewEntry()
		host := widget.NewEntry()
		port := widget.NewEntry()
		nick := widget.NewEntry()
		username := widget.NewEntry()
		password := widget.NewPasswordEntry()
		saslUser := widget.NewEntry()
		saslPassword := widget.NewPasswordEntry()
		ssl := widget.NewCheck("TLS", nil)
		autoConnect := widget.NewCheck("Connect automatically", nil)
		autoJoin := widget.NewEntry()
		perform := widget.NewEntry()
		name.SetText(n.Name)
		host.SetText(n.Host)
		port.SetText(strconv.Itoa(n.Port))
		nick.SetText(n.Nickname)
		username.SetText(n.Username)
		saslUser.SetText(n.SASLUsername)
		ssl.SetChecked(n.SSL)
		autoConnect.SetChecked(n.AutoConnect)
		autoJoin.SetText(strings.Join(n.AutoJoinChannels, ", "))
		perform.SetText(strings.Join(n.PerformCommands, "\n"))
		if n.PerformCommandCount > 0 && n.PerformCommands == nil {
			perform.SetPlaceHolder(fmt.Sprintf("%d stored commands are hidden; leave blank to keep", n.PerformCommandCount))
		}
		clearPerform := widget.NewCheck("Clear stored perform commands", nil)
		items := []*widget.FormItem{
			widget.NewFormItem("Name", name),
			widget.NewFormItem("Host", host),
			widget.NewFormItem("Port", port),
			widget.NewFormItem("Nickname", nick),
			widget.NewFormItem("Username", username),
			widget.NewFormItem("Password (blank keeps existing)", password),
			widget.NewFormItem("SASL username", saslUser),
			widget.NewFormItem("SASL password (blank keeps existing)", saslPassword),
			widget.NewFormItem("", ssl),
			widget.NewFormItem("", autoConnect),
			widget.NewFormItem("Auto-join channels", autoJoin),
			widget.NewFormItem("Replace perform commands (one per line)", perform),
			widget.NewFormItem("", clearPerform),
			widget.NewFormItem("", widget.NewLabel("Changing the host, port or TLS settings may clear stored secrets.")),
		}
		dialog.NewForm("Injected network", "Save", "Cancel", items, func(ok bool) {
			if !ok {
				return
			}
			portNumber, err := strconv.Atoi(strings.TrimSpace(port.Text))
			if err != nil {
				dialog.ShowError(fmt.Errorf("port must be a number"), root.w)
				return
			}
			n.Name, n.Host, n.Port, n.Nickname = strings.TrimSpace(name.Text), strings.TrimSpace(host.Text), portNumber, strings.TrimSpace(nick.Text)
			n.Username, n.SASLUsername = strings.TrimSpace(username.Text), strings.TrimSpace(saslUser.Text)
			n.SSL, n.AutoConnect = ssl.Checked, autoConnect.Checked
			n.AutoJoinChannels = strings.FieldsFunc(autoJoin.Text, func(r rune) bool { return r == ',' || r == '\n' || r == ' ' })
			if perform.Text != strings.Join(n.PerformCommands, "\n") {
				n.PerformCommands = strings.Split(strings.ReplaceAll(perform.Text, "\r\n", "\n"), "\n")
				filtered := n.PerformCommands[:0]
				for _, command := range n.PerformCommands {
					if command = strings.TrimSpace(command); command != "" {
						filtered = append(filtered, command)
					}
				}
				n.PerformCommands = filtered
			}
			if clearPerform.Checked {
				n.PerformCommands = []string{}
			}
			if value := password.Text; value != "" {
				n.Password = value
			}
			if value := saslPassword.Text; value != "" {
				n.SASLPassword = value
			}
			go func(network injected.Network) {
				err := manager.SaveNetwork(context.Background(), network)
				fyne.Do(func() {
					if err != nil {
						dialog.ShowError(err, root.w)
						return
					}
					refresh()
					dialog.ShowInformation("Injected networks", "Network saved through Injected.", root.w)
				})
			}(n)
		}, root.w).Show()
	}

	add := widget.NewButton("Add", func() { openEditor(nil) })
	edit := widget.NewButton("Edit", func() {
		if selected < 0 || selected >= len(networks) {
			return
		}
		n := networks[selected]
		openEditor(&n)
	})
	remove := widget.NewButton("Delete", func() {
		if selected < 0 || selected >= len(networks) {
			return
		}
		n := networks[selected]
		dialog.ShowConfirm("Delete Injected network", "Delete "+n.Name+"?", func(ok bool) {
			if !ok {
				return
			}
			go func(id string) {
				err := manager.DeleteNetwork(context.Background(), id)
				fyne.Do(func() {
					if err != nil {
						dialog.ShowError(err, root.w)
						return
					}
					refresh()
					dialog.ShowInformation("Injected networks", "Network deleted through Injected.", root.w)
				})
			}(n.ID)
		}, root.w)
	})
	action := func(name string, call func(context.Context, string) error) {
		if selected < 0 || selected >= len(networks) {
			return
		}
		id := networks[selected].ID
		go func() {
			err := call(context.Background(), id)
			fyne.Do(func() {
				if err != nil {
					dialog.ShowError(err, root.w)
					return
				}
				refresh()
				dialog.ShowInformation("Injected networks", "Network "+name+" requested.", root.w)
			})
		}()
	}
	connect := widget.NewButton("Connect", func() { action("connect", manager.ConnectNetwork) })
	disconnect := widget.NewButton("Disconnect", func() { action("disconnect", manager.DisconnectNetwork) })
	reconnect := widget.NewButton("Reconnect", func() { action("reconnect", manager.ReconnectNetwork) })
	if gate, ok := manager.(interface{ APIScopeAllowed(string) bool }); ok && !gate.APIScopeAllowed("manage") {
		for _, button := range []*widget.Button{add, edit, remove, connect, disconnect, reconnect} {
			button.Disable()
		}
	}
	close := widget.NewButton("Close", nil)
	d = dialog.NewCustom("Injected networks", "Close", container.NewBorder(nil, container.NewHBox(add, edit, remove, connect, disconnect, reconnect, close), nil, nil, list), root.w)
	close.OnTapped = func() { d.Hide() }
	d.Show()
	fitNetworkDialog(d, root.w, len(networks), 700)
	refresh()
}
