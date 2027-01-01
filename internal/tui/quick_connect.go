package tui

import (
	"errors"
	"strings"

	"github.com/rivo/tview"

	"github.com/rnocx/irkki/internal/core"
)

func (a *app) profileNames() []string {
	names := make([]string, len(a.profiles))
	for i, p := range a.profiles {
		names[i] = p.Name
	}
	return names
}

// reloadProfiles picks up profiles saved by another Irkki process.
func (a *app) reloadProfiles() bool {
	if !a.persist {
		return true
	}
	a.saveSettingsNow()
	profiles, err := core.LoadProfiles()
	if err == nil {
		a.profiles = profiles
		a.profileBase = core.CloneProfiles(profiles)
	} else if !core.MissingProfiles(err) {
		a.message(err.Error())
		return false
	}
	return true
}

// quickConnect handles /connect name.
func (a *app) quickConnect(name string) {
	if a.credentialStorePending {
		a.message("Checking saved-password storage; try again shortly")
		return
	}
	if !a.reloadProfiles() {
		return
	}
	names := a.profileNames()
	found := core.FindName(names, name)
	switch {
	case len(names) == 0:
		a.message("No saved profiles. Use /connect to add one")
	case len(found) == 0:
		a.message("No saved profile named " + clean(name) + ". Saved: " + clean(strings.Join(names, ", ")))
	case len(found) > 1:
		a.message("Several profiles are named " + clean(name) + ". Use /connect to pick one")
	default:
		a.connectSaved(a.profiles[found[0]])
	}
}

// quickDisconnect disconnects the saved server by that name.
func (a *app) quickDisconnect(name string) {
	names := a.profileNames()
	found := core.FindName(names, name)
	switch {
	case len(found) == 0:
		a.message("No saved server named " + clean(name))
	case len(found) > 1:
		a.message("Several servers are named " + clean(name) + " · rename one first")
	default:
		p := a.profiles[found[0]]
		n := a.openNetwork(p.ID)
		if n == nil || n.status == "disconnected" {
			a.message(clean(p.Name) + " is not connected")
			return
		}
		a.disconnectNetwork(n)
		a.message("Disconnected " + clean(p.Name))
	}
}

// connectSaved connects a saved profile. It reads remembered secrets first and
// asks for a password when the profile needs one and none is stored.
func (a *app) connectSaved(p core.Profile) {
	secret := ""
	for _, n := range a.networks {
		if n.profile.ID != p.ID {
			continue
		}
		if n.status == "connected" || n.status == "connecting" {
			a.selectBuffer(selection{n, "Server"})
			a.message(clean(p.Name) + " is already " + n.status)
			return
		}
		if core.CredentialKey(n.profile, false) == core.CredentialKey(p, false) {
			secret = n.secret // typed earlier in this session
		}
		if p.SSHSecret == "" && core.CredentialKey(n.profile, true) == core.CredentialKey(p, true) {
			p.SSHSecret = n.profile.SSHSecret
		}
	}
	if secret == "" && !p.RememberPassword {
		secret = p.Password // written in config.toml
	}
	needPassword := secret == "" && p.RememberPassword
	needSSH := p.SSHSecret == "" && p.RememberSSH
	if !needPassword && !needSSH {
		a.connectWith(p, secret)
		return
	}
	store := a.keychain
	go func() {
		var passwordErr, sshErr error
		if store == nil {
			passwordErr = errors.New("saved-password store is unavailable")
			sshErr = passwordErr
		} else {
			if needPassword {
				secret, passwordErr = store.Get(core.CredentialKey(p, false))
			}
			if needSSH {
				p.SSHSecret, sshErr = store.Get(core.CredentialKey(p, true))
			}
		}
		a.post(func() {
			switch {
			case lockedErr(passwordErr) || lockedErr(sshErr):
				a.unlockVault(func(ok bool) {
					if ok {
						a.connectSaved(p)
					} else {
						a.message("Saved passwords are locked; not connecting")
					}
				})
			case needSSH && sshErr != nil:
				a.message("Cannot read the saved SSH secret: " + sshErr.Error())
			default:
				if needPassword && passwordErr != nil {
					a.message("Cannot read the saved password: " + passwordErr.Error())
				}
				a.connectWith(p, secret)
			}
		})
	}()
}

func (a *app) connectWith(p core.Profile, secret string) {
	if secret != "" || p.SASLUser == "" && p.Backend != "weechat" && !core.IsInjectedBackend(p.Backend) {
		a.connect(p, secret, "")
		return
	}
	a.askPassword(p, "Connect", func(typed string) { a.connect(p, typed, "") })
}

// askPassword asks for the password a connection signs in with, and says where
// it will be sent before it is typed.
func (a *app) askPassword(p core.Profile, verb string, then func(string)) {
	label := "Password"
	if core.IsInjectedBackend(p.Backend) {
		label = "API token"
	}
	secret := ""
	form := tview.NewForm()
	form.AddPasswordField(label, "", 32, '*', func(text string) { secret = text })
	// Each on a row of its own, so a long address can't push the warning away.
	if p.PublicOnly {
		form.AddTextView("", "A relay guest chose this address", 46, 1, false, false)
	}
	form.AddTextView("", "Sent to "+tview.Escape(core.ShortAddress(p.Address, 38)), 46, 1, false, false)
	form.AddButton(verb, func() {
		if secret == "" {
			return
		}
		a.dismiss()
		then(secret)
	}).AddButton("Cancel", a.dismiss).SetCancelFunc(a.dismiss)
	a.modal(verb+" "+clean(p.Name), form)
}
