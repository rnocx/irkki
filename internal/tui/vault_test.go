package tui

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
	"github.com/rivo/tview"
)

func vaultApp(t *testing.T) (*app, *credentials.Vault) {
	t.Helper()
	v := credentials.NewVault(filepath.Join(t.TempDir(), "credentials.enc"))
	v.SetKDF(credentials.KDF{Time: 1, Memory: 8, Threads: 1})
	a := newApp()
	a.vault, a.keychain = v, v
	// A write still running would race the removal of the vault's folder.
	t.Cleanup(a.writes.Wait)
	return a, v
}

// fillIRC fills the plain IRC form with an account and a password to remember.
func fillIRC(f *tview.Form) {
	f.GetFormItemByLabel("Name ").(*tview.InputField).SetText("Libera")
	f.GetFormItemByLabel("Server:port / URL ").(*tview.InputField).SetText("irc.libera.chat:6697")
	f.GetFormItemByLabel("Nickname ").(*tview.InputField).SetText("alice")
	f.GetFormItemByLabel("Account username ").(*tview.InputField).SetText("alice")
	f.GetFormItemByLabel("Password ").(*tview.InputField).SetText("token-canary")
	f.GetFormItemByLabel("Save password in encrypted file ").(*tview.Checkbox).SetChecked(true)
}

func TestSaveAsksForMasterPasswordThenCompletes(t *testing.T) {
	a, v := vaultApp(t)
	runSim(t, a)
	a.ui.QueueUpdateDraw(func() {
		a.connectionDialog()
		f := a.frontForm()
		fillIRC(f)
		pressButton(f, "Save")
	})
	// A locked vault is not an error: the master password is asked for.
	waitSim(t, a, func() bool { f := a.frontForm(); return f != nil && f.GetFormItemByLabel("Repeat password") != nil })
	a.ui.QueueUpdateDraw(func() {
		if len(a.profiles) != 0 {
			t.Error("profile saved before the vault was unlocked")
		}
		f := a.frontForm()
		f.GetFormItemByLabel("Master password").(*tview.InputField).SetText("hunter2")
		f.GetFormItemByLabel("Repeat password").(*tview.InputField).SetText("different")
		pressButton(f, "Create")
		if v.Exists() {
			t.Error("created with mismatching passwords")
		}
		f.GetFormItemByLabel("Repeat password").(*tview.InputField).SetText("hunter2")
		pressButton(f, "Create")
	})
	waitSim(t, a, func() bool { return len(a.profiles) == 1 && !a.pages.HasPage("dialog") })
	a.ui.QueueUpdateDraw(func() {
		p := a.profiles[0]
		if got, err := v.Get(core.CredentialKey(p, false)); err != nil || got != "token-canary" {
			t.Errorf("secret not in the vault: %q, %v", got, err)
		}
	})
	v.Lock()
	w := credentials.NewVault(v.Path())
	if err := w.Unlock("hunter2"); err != nil {
		t.Errorf("reopen: %v", err)
	}
}

func TestCancellingTheUnlockKeepsTheConnectionForm(t *testing.T) {
	a, v := vaultApp(t)
	runSim(t, a)
	a.ui.QueueUpdateDraw(func() {
		a.connectionDialog()
		f := a.frontForm()
		fillIRC(f)
		pressButton(f, "Save")
	})
	waitSim(t, a, func() bool { f := a.frontForm(); return f != nil && f.GetFormItemByLabel("Repeat password") != nil })
	a.ui.QueueUpdateDraw(func() { pressButton(a.frontForm(), "Cancel") })
	waitSim(t, a, func() bool {
		f := a.frontForm()
		return f != nil && f.GetFormItemByLabel("Password ") != nil &&
			f.GetFormItemByLabel("Password ").(*tview.InputField).GetText() == "token-canary"
	})
	a.ui.QueueUpdateDraw(func() {
		if len(a.profiles) != 0 || v.Exists() {
			t.Error("cancelling saved something")
		}
	})
}

func TestVaultCommandLocksAndReportsState(t *testing.T) {
	a, v := vaultApp(t)
	if err := v.Create("pw"); err != nil {
		t.Fatal(err)
	}
	if !a.vaultCommand("/vault lock") || v.Unlocked() {
		t.Fatal("/vault lock did not lock")
	}
	a.vaultCommand("/vault")
	if got := a.status.GetText(true); !strings.Contains(got, "locked") || !strings.Contains(got, "encrypted file") {
		t.Errorf("status = %q", got)
	}
	if a.vaultCommand("/vaultx") || a.vaultCommand("hello") {
		t.Error("matched another command")
	}
	plain := newApp()
	plain.vaultCommand("/vault")
	if got := plain.status.GetText(true); !strings.Contains(got, "OS keychain") {
		t.Errorf("without a vault: %q", got)
	}
}

func TestLockedErrorIsRecognisedThroughWrapping(t *testing.T) {
	if !lockedErr(credentials.ErrLocked) || !lockedErr(errors.Join(errors.New("x"), credentials.ErrLocked)) || lockedErr(errors.New("x")) {
		t.Error("lockedErr")
	}
}
