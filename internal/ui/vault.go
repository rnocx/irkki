package ui

import (
	"errors"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
)

func (v *view) credentialStore() credentials.Store {
	if v.workspace != nil && v.workspace.keychain != nil {
		return v.workspace.keychain
	}
	return credentials.OS{}
}

func (v *view) credentialStoreName() string {
	if v.workspace != nil && v.workspace.vault != nil {
		return "encrypted file"
	}
	return "OS keychain"
}

func (v *view) credentialHint(saved, current connectionProfile, ssh bool) string {
	return strings.Replace(core.CredentialHint(saved, current, ssh), "Keychain", v.credentialStoreName(), 1)
}

func (v *view) resolveCredentials(done func()) {
	s := v.workspace
	if s.resolvingCredentials {
		return
	}
	s.resolvingCredentials = true
	progress := dialog.NewCustomWithoutButtons("Saved passwords", widget.NewLabel("Opening saved-password storage…"), v.w)
	progress.Show()
	go func() {
		store, vault, err := core.ResolveCredentialStore()
		fyne.Do(func() {
			s.resolvingCredentials = false
			progress.Hide()
			if s.closed {
				return
			}
			if err != nil {
				dialog.ShowError(err, v.w)
				return
			}
			s.keychain, s.vault = store, vault
			done()
		})
	}()
}

func (v *view) unlockCredentials(done func(bool)) {
	if v.workspace == nil || v.workspace.vault == nil || v.workspace.vault.Unlocked() {
		done(true)
		return
	}
	vault := v.workspace.vault
	creating := !vault.Exists()
	master := widget.NewPasswordEntry()
	items := []*widget.FormItem{widget.NewFormItem("Master password", master)}
	repeat := widget.NewPasswordEntry()
	title, action := "Unlock saved passwords", "Unlock"
	if creating {
		title, action = "Create a master password", "Create"
		items = append(items, widget.NewFormItem("Repeat password", repeat))
	}
	dialog.ShowForm(title, action, "Cancel", items, func(ok bool) {
		if !ok {
			done(false)
			return
		}
		password := master.Text
		if password == "" || (creating && password != repeat.Text) {
			dialog.ShowError(errors.New("enter matching, nonempty master passwords"), v.w)
			done(false)
			return
		}
		go func() {
			var err error
			if creating {
				err = vault.Create(password)
			} else {
				err = vault.Unlock(password)
			}
			fyne.Do(func() {
				if err != nil {
					dialog.ShowError(err, v.w)
					done(false)
					return
				}
				done(true)
			})
		}()
	}, v.w)
}
