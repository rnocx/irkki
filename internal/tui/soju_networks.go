package tui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func (a *app) sojuNetworksDialog(parent *network) {
	if parent == nil || parent.profile.Bouncer != "soju" || parent.profile.NetworkID != "" || parent.irc == nil {
		a.message("Select a connected soju account")
		return
	}
	if parent.sojuNetworks == nil {
		parent.sojuNetworks = map[string]core.DiscoveredNetwork{}
	}
	list := tview.NewList().ShowSecondaryText(true)
	setItems := func() {
		list.Clear()
		ids := make([]string, 0, len(parent.sojuNetworks))
		for id := range parent.sojuNetworks {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			n := parent.sojuNetworks[id]
			list.AddItem(n.Name, fmt.Sprintf("%s:%d · %s", n.Host, n.Port, n.State), 0, func() { a.sojuNetworkEditor(parent, n) })
		}
		if len(ids) == 0 {
			list.AddItem("No soju networks", "Press a to add one", 0, nil)
		}
	}
	refresh := func() {
		go func() {
			err := parent.irc.BouncerNetworks()
			a.post(func() {
				if err != nil {
					a.message(err.Error())
					return
				}
				setItems()
			})
		}()
		time.AfterFunc(700*time.Millisecond, func() { a.post(setItems) })
	}
	list.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		index := list.GetCurrentItem()
		ids := make([]string, 0, len(parent.sojuNetworks))
		for id := range parent.sojuNetworks {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		switch event.Key() {
		case tcell.KeyRune:
			switch event.Rune() {
			case 'a', 'A':
				a.sojuNetworkEditor(parent, core.DiscoveredNetwork{})
				return nil
			case 'e', 'E':
				if index >= 0 && index < len(ids) {
					a.sojuNetworkEditor(parent, parent.sojuNetworks[ids[index]])
				}
				return nil
			case 'd', 'D':
				if index >= 0 && index < len(ids) {
					id := ids[index]
					go func() {
						err := parent.irc.DeleteBouncerNetwork(id)
						a.post(func() {
							if err != nil {
								a.message(err.Error())
								return
							}
							a.message("soju network deleted")
							refresh()
						})
					}()
				}
				return nil
			case 'r', 'R':
				refresh()
				return nil
			}
		}
		return event
	})
	list.SetDoneFunc(a.dismiss)
	setItems()
	a.listModal("soju networks · a add · Enter/e edit · d delete · r refresh", list, 8)
	refresh()
}

func (a *app) sojuNetworkEditor(parent *network, existing core.DiscoveredNetwork) {
	n := existing
	name := tview.NewInputField().SetLabel("Name ").SetText(n.Name)
	host := tview.NewInputField().SetLabel("Host ").SetText(n.Host)
	portText := "6697"
	if n.Port > 0 {
		portText = strconv.Itoa(n.Port)
	}
	port := tview.NewInputField().SetLabel("Port ").SetText(portText)
	nick := tview.NewInputField().SetLabel("Nickname ").SetText(n.Nickname)
	user := tview.NewInputField().SetLabel("Username ").SetText(n.Username)
	pass := tview.NewInputField().SetLabel("Password ").SetMaskCharacter('*')
	tls := tview.NewCheckbox().SetLabel("Enable TLS ").SetChecked(n.ID == "" || n.TLS)
	form := tview.NewForm()
	for _, item := range []tview.FormItem{name, host, port, nick, user, pass, tls} {
		form.AddFormItem(item)
	}
	if parent.profile.PublicOnly {
		form.AddTextView("", "A relay guest chose this address", 58, 1, false, false)
		form.AddTextView("", "Sent to "+tview.Escape(core.ShortAddress(parent.profile.Address, 50)), 58, 1, false, false)
	}
	form.AddButton("Save", func() {
		portNumber, err := strconv.Atoi(strings.TrimSpace(port.GetText()))
		if err != nil {
			a.message("Port must be a number")
			return
		}
		updated := irc.BouncerNetwork{ID: n.ID, Name: strings.TrimSpace(name.GetText()), Host: strings.TrimSpace(host.GetText()), Port: portNumber, Nickname: strings.TrimSpace(nick.GetText()), Username: strings.TrimSpace(user.GetText()), Password: pass.GetText(), TLS: tls.IsChecked()}
		if updated.Password == "" {
			updated.Password = n.Password
		}
		go func() {
			var err error
			if updated.ID == "" {
				err = parent.irc.AddBouncerNetwork(updated)
			} else {
				err = parent.irc.ChangeBouncerNetwork(updated)
			}
			a.post(func() {
				if err != nil {
					a.message(err.Error())
					return
				}
				a.dismiss()
				a.message("soju network saved")
				a.sojuNetworksDialog(parent)
			})
		}()
	}).AddButton("Cancel", a.dismiss)
	a.modal("soju network", form)
}
