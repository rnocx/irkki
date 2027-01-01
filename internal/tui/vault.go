package tui

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/rivo/tview"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
)

const (
	storeKeychain = "OS keychain"
	storeFile     = "encrypted file"
)

// storeName is where saved passwords live, as the dialogs and messages say it.
func (a *app) storeName() string {
	if a.vault != nil {
		return storeFile
	}
	return storeKeychain
}

// vaultPath is the encrypted password file, next to config.toml.
func vaultPath() (string, error) {
	path, err := core.ConfigPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(path), "credentials.enc"), nil
}

// chooseCredentialStore picks the OS keychain or the encrypted file. With the
// default "auto" the keychain is used when it answers, and the file when it does
// not, which is the case on a machine without a keychain service.
func (a *app) chooseCredentialStore() {
	a.credentialStorePending = true
	go func() {
		store, vault, err := core.ResolveCredentialStore()
		a.post(func() {
			a.credentialStorePending = false
			if err != nil {
				a.browser.storeFailed = true
				a.message("Cannot open saved-password storage: " + err.Error())
				a.resume()
				return
			}
			a.keychain, a.vault = store, vault
			a.resume()
			a.startRemotes()
			a.autostartRelay()
		})
	}()
}

// unlockVault asks for the master password, creating the file the first time,
// and calls done on the UI goroutine with whether the vault is now open. Callers
// show their own dialog again from done.
func (a *app) unlockVault(done func(ok bool)) {
	v := a.vault
	if v == nil || v.Unlocked() {
		done(v != nil)
		return
	}
	creating := !v.Exists()
	form := tview.NewForm()
	master, repeat := "", ""
	title, action := "Unlock saved passwords", "Unlock"
	if creating {
		title, action = "Create a master password", "Create"
		form.AddTextView("", "Passwords you save are kept in an encrypted file, opened with this master password. It cannot be recovered: if you forget it, delete "+clean(v.Path())+" and enter your passwords again.", 54, 5, false, false)
	}
	form.AddPasswordField("Master password", "", 32, '*', func(s string) { master = s })
	if creating {
		form.AddPasswordField("Repeat password", "", 32, '*', func(s string) { repeat = s })
	}
	finish := func(ok bool) { a.dismiss(); done(ok) }
	busy := false
	form.AddButton(action, func() {
		if busy {
			return
		}
		switch {
		case master == "":
			a.message("Enter the master password")
			return
		case creating && master != repeat:
			a.message("The two passwords differ")
			return
		}
		busy = true
		go func() {
			var err error
			if creating {
				err = v.Create(master)
			} else {
				err = v.Unlock(master)
			}
			a.post(func() {
				busy = false
				if err != nil {
					a.message(err.Error())
					return
				}
				a.message("Saved passwords unlocked")
				finish(true)
				a.startRemotes()
				a.autostartRelay()
			})
		}()
	}).AddButton("Cancel", func() { finish(false) })
	form.SetCancelFunc(func() { finish(false) })
	a.modal(title, form)
}

// changeVaultPassword asks for the old and new master password.
func (a *app) changeVaultPassword() {
	v := a.vault
	form := tview.NewForm()
	current, next, repeat := "", "", ""
	form.AddPasswordField("Current password", "", 32, '*', func(s string) { current = s })
	form.AddPasswordField("New password", "", 32, '*', func(s string) { next = s })
	form.AddPasswordField("Repeat new", "", 32, '*', func(s string) { repeat = s })
	busy := false
	form.AddButton("Change", func() {
		if busy {
			return
		}
		if next != repeat {
			a.message("The two new passwords differ")
			return
		}
		busy = true
		go func() {
			err := v.ChangePassword(current, next)
			a.post(func() {
				busy = false
				if err != nil {
					a.message(err.Error())
					return
				}
				a.dismiss()
				a.message("Master password changed")
			})
		}()
	}).AddButton("Cancel", a.dismiss)
	form.SetCancelFunc(a.dismiss)
	a.modal("Change master password", form)
}

// vaultCommand handles /vault [lock|unlock|passwd].
func (a *app) vaultCommand(text string) bool {
	fields := strings.Fields(text)
	if len(fields) == 0 || !strings.EqualFold(fields[0], "/vault") {
		return false
	}
	v := a.vault
	if v == nil {
		a.message("Saved passwords use the OS keychain; /vault applies to the encrypted file (credential_store = \"file\")")
		return true
	}
	sub := ""
	if len(fields) > 1 {
		sub = strings.ToLower(fields[1])
	}
	switch sub {
	case "":
		state := "locked"
		if v.Unlocked() {
			state = "unlocked"
		} else if !v.Exists() {
			state = "not created yet"
		}
		a.message("Saved passwords: " + storeFile + " " + clean(v.Path()) + " (" + state + ") · /vault lock|unlock|passwd")
	case "lock":
		a.stopRelay()
		a.stopWeb()
		v.Lock()
		a.message("Saved passwords locked")
	case "unlock":
		if v.Unlocked() {
			a.message("Saved passwords are already unlocked")
			return true
		}
		a.unlockVault(func(bool) {})
	case "passwd", "password":
		if !v.Exists() {
			a.message("No master password yet; it is created when you first save a password")
			return true
		}
		if !v.Unlocked() {
			a.unlockVault(func(ok bool) {
				if ok {
					a.changeVaultPassword()
				}
			})
			return true
		}
		a.changeVaultPassword()
	default:
		a.message("Use /vault lock, /vault unlock or /vault passwd")
	}
	return true
}

// lockedErr reports whether err means the vault needs its master password.
func lockedErr(err error) bool { return errors.Is(err, credentials.ErrLocked) }
