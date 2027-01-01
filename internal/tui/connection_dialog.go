package tui

import (
	"errors"
	"fmt"
	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/injected"
	"net"
	"net/url"
	"strings"
)

func (a *app) connectionDialog() {
	if a.credentialStorePending {
		a.message("Checking saved-password storage; try again shortly")
		return
	}
	if !a.reloadProfiles() {
		return
	}
	var p core.Profile
	var original core.Profile
	listed := core.CloneProfiles(a.profiles) // what the choices are labelled from
	form := tview.NewForm()
	names := []string{"New connection"}
	for _, saved := range a.profiles {
		names = append(names, saved.Name)
	}
	name := tview.NewInputField().SetLabel("Name ")
	address := tview.NewInputField().SetLabel("Server:port / URL ")
	nick := tview.NewInputField().SetLabel("Nickname ").SetText("irkki_guest")
	user := tview.NewInputField().SetLabel("Account username ")
	account := tview.NewInputField().SetLabel("Account name ")
	password := tview.NewInputField().SetLabel("Password ").SetMaskCharacter('*')
	backend := tview.NewDropDown().SetLabel("Backend ").SetOptions([]string{"IRC", "WeeChat API", "soju (all networks)", "Injected", "ZNC (all networks)"}, nil).SetCurrentOption(0)
	tls := tview.NewCheckbox().SetLabel("Enable TLS ").SetChecked(true)
	reconnect := tview.NewCheckbox().SetLabel("Reconnect automatically ").SetChecked(true)
	remember := tview.NewCheckbox().SetLabel("Save password in " + a.storeName() + " ")
	refreshCredentialHint := func() {}
	countUnmarked := tview.NewCheckbox().SetLabel("Unread history without a marker ")
	var savedItem tview.FormItem
	backend.SetSelectedFunc(func(_ string, index int) {
		password.SetText("")
		password.SetLabel("Password ")
		remember.SetLabel("Save password in " + a.storeName() + " ")
		if savedItem != nil {
			for form.GetFormItemCount() > 0 {
				form.RemoveFormItem(0)
			}
			form.AddFormItem(savedItem)
			items := []tview.FormItem{name, address, nick, user, password, backend, tls, remember, reconnect}
			if index == 3 {
				items = []tview.FormItem{name, address, account, password, backend, tls, remember, reconnect, countUnmarked}
			}
			for _, item := range items {
				form.AddFormItem(item)
			}
		}
		if index == 3 {
			password.SetLabel("API token ")
			remember.SetLabel("Save API token in " + a.storeName() + " ")
			if address.GetText() == "" {
				address.SetText("injected-irc.com:443")
			}
		}
		refreshCredentialHint()
	})
	form.AddDropDown("Saved", names, 0, func(_ string, i int) {
		if i == 0 {
			account.SetText("")
			p = core.Profile{}
			original = core.Profile{}
			name.SetText("")
			address.SetText("")
			nick.SetText("irkki_guest")
			user.SetText("")
			password.SetText("")
			backend.SetCurrentOption(0)
			tls.SetChecked(true)
			remember.SetChecked(false)
			countUnmarked.SetChecked(false)
			reconnect.SetChecked(true)
			refreshCredentialHint()
			return
		}
		p = listed[i-1]
		if current, found := a.savedProfile(p.ID); found {
			p = current
		} else {
			a.message(clean(p.Name) + " is no longer saved")
		}
		account.SetText(p.AccountName)
		original = p
		name.SetText(p.Name)
		address.SetText(p.Address)
		nick.SetText(p.Nick)
		user.SetText(p.SASLUser)
		password.SetText("")
		tls.SetChecked(!p.DisableTLS)
		remember.SetChecked(p.RememberPassword)
		countUnmarked.SetChecked(p.InjectedCountUnmarked)
		reconnect.SetChecked(p.Reconnect)
		index := 0
		if p.Backend == "weechat" {
			index = 1
		} else if p.Backend == "injected-api" {
			index = 3
		} else if p.Bouncer == "soju" {
			index = 2
		} else if p.Bouncer == "znc" {
			index = 4
		}
		backend.SetCurrentOption(index)
		refreshCredentialHint()
	})
	savedItem = form.GetFormItem(0)
	for _, item := range []tview.FormItem{name, address, nick, user, password, backend, tls, remember, reconnect} {
		form.AddFormItem(item)
	}
	refreshCredentialHint = func() {
		candidate := p
		candidate.Address = strings.TrimSpace(address.GetText())
		candidate.SASLUser = user.GetText()
		candidate.DisableTLS = !tls.IsChecked()
		candidate.Backend, candidate.Bouncer = "", ""
		index, _ := backend.GetCurrentOption()
		switch index {
		case 1:
			candidate.Backend = "weechat"
			candidate.SASLUser = ""
			if u, err := url.Parse(candidate.Address); err == nil {
				if candidate.DisableTLS {
					u.Scheme = "ws"
				} else {
					u.Scheme = "wss"
				}
				candidate.Address = u.String()
			}
		case 2:
			candidate.Bouncer = "soju"
		case 4:
			candidate.Bouncer = "znc"
		case 3:
			candidate.Backend = "injected-api"
			candidate.SASLUser = ""
		}
		password.SetPlaceholder(strings.Replace(core.CredentialHint(original, candidate, false), "Keychain", a.storeName(), 1))
	}
	address.SetChangedFunc(func(string) { refreshCredentialHint() })
	user.SetChangedFunc(func(string) { refreshCredentialHint() })
	tls.SetChangedFunc(func(bool) { refreshCredentialHint() })
	refreshCredentialHint()
	busy := false
	var submit func(connect bool)
	submit = func(connect bool) {
		if busy {
			return
		}
		old := original
		p.Name = strings.TrimSpace(name.GetText())
		p.Address = strings.TrimSpace(address.GetText())
		p.Nick = nick.GetText()
		p.SASLUser = user.GetText()
		p.DisableTLS = !tls.IsChecked()
		if p.SSHHost == "" {
			p.RememberSSH = false
		}
		p.RememberPassword = remember.IsChecked()
		p.Reconnect = reconnect.IsChecked()
		_, kind := backend.GetCurrentOption()
		p.Backend = ""
		p.Bouncer = ""
		if kind == "ZNC (all networks)" {
			p.Bouncer = "znc"
			p.NetworkID = ""
		}
		if kind == "soju (all networks)" {
			p.Bouncer = "soju"
			p.NetworkID = ""
		}
		p.InjectedCountUnmarked = kind == "Injected" && countUnmarked.IsChecked()
		if kind == "Injected" {
			p.Backend = "injected-api"
			p.AccountName = strings.TrimSpace(account.GetText())
			p.Bouncer = ""
			p.NetworkID = ""
			p.SASLUser = ""
			if p.Address == "" {
				p.Address = "injected-irc.com:443"
			}
			if p.Nick == "" {
				p.Nick = "irkki"
			}
		}
		if kind == "WeeChat API" {
			p.Backend = "weechat"
			p.SASLUser = ""
		}
		if p.Bouncer == "soju" && (p.SASLUser == "" || strings.ContainsAny(p.SASLUser, "/ \r\n\x00:")) {
			a.message("Enter your soju account username without /network")
			return
		}
		if p.Bouncer == "znc" && (p.SASLUser == "" || strings.ContainsAny(p.SASLUser, "/ \r\n\x00:")) {
			a.message("Enter your ZNC username without /network")
			return
		}
		if p.Backend == "weechat" {
			u, e := url.Parse(p.Address)
			if e != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "ws" && u.Scheme != "wss") {
				a.message("Enter ws://host:port/api or wss://host:port/api")
				return
			}
			if p.DisableTLS {
				u.Scheme = "ws"
			} else {
				u.Scheme = "wss"
			}
			p.Address = u.String()
		} else {
			if _, _, e := net.SplitHostPort(p.Address); e != nil {
				a.message("Enter server:port")
				return
			}
			if p.Nick == "" || strings.ContainsAny(p.Nick, " \r\n\x00:") {
				a.message("Enter a valid nickname")
				return
			}
		}
		if p.Name == "" || p.Address == "" {
			a.message("Enter a name and server address")
			return
		}
		if p.ID == "" {
			p.ID = fmt.Sprintf("tui-%d", nextID())
		}
		secret := password.GetText()
		candidate := p
		candidate.PublicOnly = publicAddressKept(original, candidate)
		owner := a.pages.GetPage("dialog")
		busy = true
		for i := 0; i < form.GetButtonCount(); i++ {
			if form.GetButton(i).GetLabel() != "Cancel" {
				form.GetButton(i).SetDisabled(true)
			}
		}
		go func() {
			change, err := core.StageCredentials(a.keychain, old, &candidate, &secret, connect)
			if err == nil {
				saved := false
				a.post(func() {
					// A relay guest can change or remove a server while its
					// form is open here.
					if old.ID != "" {
						current, found := a.savedProfile(old.ID)
						if !found || !sameConnection(current, old) {
							err = errors.New("this connection changed meanwhile · cancel and open Connections again")
							return
						}
						// The form has no field for these, so they stay as they
						// are now.
						candidate.Channels, candidate.ClosedBuffers = current.Channels, current.ClosedBuffers
					}
					previous := core.CloneProfiles(a.profiles)
					found := false
					for i, existing := range a.profiles {
						if existing.ID == candidate.ID {
							a.profiles[i] = candidate
							found = true
						}
					}
					if !found {
						a.profiles = append(a.profiles, candidate)
					}
					err = a.commitProfiles()
					saved = err == nil
					if !saved {
						a.profiles = previous
					}
				})
				if saved {
					// What follows is measured against what was just written, even
					// if the old password can't be cleared.
					a.post(func() { original, p = candidate, candidate })
					err = change.Commit()
				} else {
					err = errors.Join(err, change.Rollback())
				}
			}
			a.post(func() {
				busy = false
				for i := 0; i < form.GetButtonCount(); i++ {
					form.GetButton(i).SetDisabled(false)
				}
				active := a.pages.GetPage("dialog") == owner
				if lockedErr(err) && active {
					// Ask for the master password, then save again.
					a.dismiss()
					a.unlockVault(func(ok bool) {
						a.modal("Connection", form)
						if ok {
							submit(connect)
						}
					})
					return
				}
				if err != nil {
					a.message(err.Error())
					if active {
						a.connectionError(err, form)
					}
					return
				}
				original = candidate
				p = candidate
				if active {
					a.dismiss()
				}
				if connect && active {
					a.connect(candidate, secret, "")
				} else {
					if candidate.RememberPassword || candidate.RememberSSH {
						a.message("Connection saved; saved secrets verified in " + a.storeName())
					} else {
						a.message("Connection saved")
					}
				}
			})
		}()
	}

	form.AddButton("SSH / TLS", func() {
		p.Address = address.GetText()
		a.dismiss()
		a.transportDialog(p, func(updated core.Profile) { p = updated; refreshCredentialHint(); a.modal("Connection", form) }, original)
	})
	var forget func()
	forget = func() {
		if p.ID == "" {
			return
		}
		old := original
		a.writes.Add(1)
		go func() {
			store := a.keychain
			for _, ssh := range []bool{false, true} {
				if (ssh && old.RememberSSH) || (!ssh && old.RememberPassword) {
					if e := store.Delete(core.CredentialKey(old, ssh)); e != nil {
						a.writes.Done()
						a.post(func() {
							if lockedErr(e) {
								a.dismiss()
								a.unlockVault(func(ok bool) {
									a.modal("Connection", form)
									if ok {
										forget()
									}
								})
								return
							}
							a.message(e.Error())
						})
						return
					}
				}
			}
			a.writes.Done()
			a.post(func() {
				p.RememberPassword = false
				original.RememberPassword = false
				original.RememberSSH = false
				p.RememberSSH = false
				p.SSHSecret = ""
				remember.SetChecked(false)
				password.SetText("")
				refreshCredentialHint()
				for i, saved := range a.profiles {
					if saved.ID == p.ID {
						a.profiles[i].RememberPassword = false
						a.profiles[i].RememberSSH = false
					}
				}
				if a.persist {
					if e := a.commitProfiles(); e != nil {
						a.message(e.Error())
						return
					}
				}
				a.message("Saved passwords removed from the " + a.storeName())
			})
		}()
	}
	form.AddButton("Forget secrets", forget)
	var deleteProfile func()
	deleteProfile = func() {
		if p.ID == "" {
			return
		}
		for _, n := range a.networks {
			if n.profile.ID == p.ID {
				a.message("Close this network before deleting its saved profile")
				return
			}
		}
		old := original
		a.writes.Add(1)
		go func() {
			for _, ssh := range []bool{false, true} {
				if (ssh && old.RememberSSH) || (!ssh && old.RememberPassword) {
					if e := a.keychain.Delete(core.CredentialKey(old, ssh)); e != nil {
						a.writes.Done()
						a.post(func() {
							if lockedErr(e) {
								a.dismiss()
								a.unlockVault(func(ok bool) {
									a.modal("Connection", form)
									if ok {
										deleteProfile()
									}
								})
								return
							}
							a.message(e.Error())
						})
						return
					}
				}
			}
			a.writes.Done()
			a.post(func() {
				for i, saved := range a.profiles {
					if saved.ID == old.ID {
						a.profiles = append(a.profiles[:i], a.profiles[i+1:]...)
						break
					}
				}
				if a.persist {
					if e := a.commitProfiles(); e != nil {
						a.message(e.Error())
						return
					}
				}
				a.dismiss()
				a.message("Saved profile deleted")
			})
		}()
	}
	form.AddButton("Delete profile", deleteProfile)
	form.AddButton("Test Injected token", func() {
		candidate := p
		candidate.Address = strings.TrimSpace(address.GetText())
		candidate.Backend = "injected-api"
		candidate.DisableTLS = !tls.IsChecked()
		token := password.GetText()
		go func() {
			summary, err := injected.CheckToken(candidate, token)
			a.post(func() {
				if password.GetText() != token || strings.TrimSpace(address.GetText()) != candidate.Address {
					return
				}
				if err != nil {
					a.message(err.Error())
					return
				}
				a.message("Verified: " + summary)
			})
		}()
	})
	utilities := []*tview.Button{}
	for form.GetButtonCount() > 0 {
		utilities = append(utilities, form.GetButton(0))
		form.RemoveButton(0)
	}
	form.SetItemPadding(0)
	form.AddButton("Connect", func() { submit(true) }).AddButton("Save", func() { submit(false) }).AddButton("Cancel", a.dismiss).AddButton("More…", func() {
		index, _ := backend.GetCurrentOption()
		if index == 3 {
			a.connectionActions(form, utilities)
		} else {
			a.connectionActions(form, utilities[:len(utilities)-1])
		}
	})
	form.SetCancelFunc(a.dismiss)
	a.modal("Connection (existing SSH settings are retained)", form)
}
