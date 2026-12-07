package ui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	"github.com/rnocx/irkki/internal/irc"
)

type sojuNetworkClient interface {
	AddBouncerNetwork(irc.BouncerNetwork) error
	ChangeBouncerNetwork(irc.BouncerNetwork) error
	DeleteBouncerNetwork(string) error
}

type sojuNetworksDialog struct {
	dialog  dialog.Dialog
	refresh func()
}

func (v *view) sojuRoot() (*view, sojuNetworkClient, bool) {
	root := v.connectionRoot()
	client, ok := root.client.(sojuNetworkClient)
	return root, client, ok && root.profile.Bouncer == "soju" && root.profile.NetworkID == ""
}

func (v *view) refreshSojuNetworksDialog() {
	if d := v.sojuNetworks; d != nil {
		d.refresh()
	}
}

func (v *view) closeSojuNetworksDialog() {
	if d := v.sojuNetworks; d != nil {
		d.dialog.Hide()
	}
}

func (v *view) manageSojuNetworks() {
	root, client, ok := v.sojuRoot()
	if !ok || !root.ready {
		dialog.ShowInformation("soju networks", "Connect to a soju account first.", v.w)
		return
	}
	if existing := root.sojuNetworks; existing != nil {
		existing.dialog.Show()
		root.refreshNetworks()
		return
	}
	generation := root.generation
	networks := map[string]discoveredNetwork{}
	var d dialog.Dialog
	load := func() {
		networks = map[string]discoveredNetwork{}
		if root.discovery == nil {
			return
		}
		for id, network := range root.discovery.networks {
			networks[id] = network
		}
	}
	load()
	list := widget.NewList(func() int { return len(networks) }, func() fyne.CanvasObject { return widget.NewLabel("") }, func(i widget.ListItemID, obj fyne.CanvasObject) {
		keys := make([]string, 0, len(networks))
		for key := range networks {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		if i < 0 || i >= len(keys) {
			return
		}
		n := networks[keys[i]]
		obj.(*widget.Label).SetText(fmt.Sprintf("%s  —  %s:%d", n.name, n.host, n.port))
	})
	selected := ""
	list.OnSelected = func(i widget.ListItemID) {
		keys := make([]string, 0, len(networks))
		for key := range networks {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		if i >= 0 && i < len(keys) {
			selected = keys[i]
		}
	}
	refresh := func() {
		root.refreshNetworks()
	}
	edit := func(id string) {
		n := networks[id]
		name := widget.NewEntry()
		name.SetText(n.name)
		host := widget.NewEntry()
		host.SetText(n.host)
		port := widget.NewEntry()
		if n.port > 0 {
			port.SetText(strconv.Itoa(n.port))
		} else {
			port.SetText("6697")
		}
		nick := widget.NewEntry()
		nick.SetText(n.nickname)
		user := widget.NewEntry()
		user.SetText(n.username)
		pass := widget.NewPasswordEntry()
		tls := widget.NewCheck("TLS", nil)
		tls.SetChecked(n.id == "" || n.tls)
		items := []*widget.FormItem{widget.NewFormItem("Name", name), widget.NewFormItem("Host", host), widget.NewFormItem("Port", port), widget.NewFormItem("Nickname", nick), widget.NewFormItem("Username", user), widget.NewFormItem("Password (blank keeps existing)", pass), widget.NewFormItem("", tls)}
		dialog.NewForm("soju network", "Save", "Cancel", items, func(ok bool) {
			if !ok || root.generation != generation {
				return
			}
			portNumber, err := strconv.Atoi(strings.TrimSpace(port.Text))
			if err != nil {
				dialog.ShowError(fmt.Errorf("port must be a number"), root.w)
				return
			}
			updated := irc.BouncerNetwork{ID: id, Name: strings.TrimSpace(name.Text), Host: strings.TrimSpace(host.Text), Port: portNumber, Nickname: strings.TrimSpace(nick.Text), Username: strings.TrimSpace(user.Text), Password: pass.Text, TLS: tls.Checked}
			if pass.Text == "" {
				updated.Password = n.password
			}
			go func() {
				var err error
				if id == "" {
					err = client.AddBouncerNetwork(updated)
				} else {
					err = client.ChangeBouncerNetwork(updated)
				}
				fyne.Do(func() {
					if root.generation != generation {
						return
					}
					if err != nil {
						dialog.ShowError(err, root.w)
						return
					}
					dialog.ShowInformation("soju networks", "Network saved.", root.w)
					refresh()
				})
			}()
		}, root.w).Show()
	}
	add := widget.NewButton("Add", func() { edit("") })
	remove := widget.NewButton("Delete", func() {
		if selected == "" {
			return
		}
		id := selected
		dialog.ShowConfirm("Delete soju network", "Delete this upstream network?", func(ok bool) {
			if !ok || root.generation != generation {
				return
			}
			go func() {
				err := client.DeleteBouncerNetwork(id)
				fyne.Do(func() {
					if root.generation != generation {
						return
					}
					if err != nil {
						dialog.ShowError(err, root.w)
						return
					}
					dialog.ShowInformation("soju networks", "Network deleted.", root.w)
					refresh()
				})
			}()
		}, root.w)
	})
	editButton := widget.NewButton("Edit", func() {
		if selected != "" {
			edit(selected)
		}
	})
	close := widget.NewButton("Close", nil)
	d = dialog.NewCustom("soju networks", "Close", container.NewBorder(nil, container.NewHBox(add, editButton, remove, close), nil, nil, list), root.w)
	state := &sojuNetworksDialog{dialog: d}
	state.refresh = func() {
		if root.generation != generation {
			return
		}
		load()
		if _, exists := networks[selected]; !exists {
			selected = ""
		}
		list.UnselectAll()
		list.Refresh()
		if selected != "" {
			keys := make([]string, 0, len(networks))
			for key := range networks {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			for i, id := range keys {
				if id == selected {
					list.Select(i)
				}
			}
		}
		fitNetworkDialog(d, root.w, len(networks), 480)
	}
	root.sojuNetworks = state
	d.SetOnClosed(func() {
		if root.sojuNetworks == state {
			root.sojuNetworks = nil
		}
	})
	close.OnTapped = func() { d.Hide() }
	d.Show()
	fitNetworkDialog(d, root.w, len(networks), 480)
	refresh()
}
