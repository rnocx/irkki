package ui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	"github.com/rnocx/irkki/internal/credentials"
)

func TestDesktopCanUnlockSharedEncryptedCredentials(t *testing.T) {
	v := featureView(t)
	vault := credentials.NewVault(filepath.Join(t.TempDir(), "credentials.enc"))
	vault.SetKDF(credentials.KDF{Time: 1, Memory: 8, Threads: 1})
	if err := vault.Create("master"); err != nil {
		t.Fatal(err)
	}
	profile := connectionProfile{ID: "saved", Address: "irc.example:6697", RememberPassword: true}
	if err := vault.Set(credentialKey(profile, false), "secret"); err != nil {
		t.Fatal(err)
	}
	vault.Lock()
	v.workspace = &workspace{keychain: vault, vault: vault}
	if !strings.Contains(v.credentialHint(profile, profile, false), "encrypted file") {
		t.Fatal("wrong credential hint")
	}
	done := make(chan bool, 1)
	v.unlockCredentials(func(ok bool) { done <- ok })
	var master *widget.Entry
	var submit *widget.Button
	visitWidgets(v.w.Canvas().Overlays().Top(), func(o fyne.CanvasObject) {
		if field, ok := o.(*widget.Entry); ok && field.Password {
			master = field
		}
		if button, ok := o.(*widget.Button); ok && button.Text == "Unlock" {
			submit = button
		}
	})
	if master == nil || submit == nil {
		t.Fatal("vault unlock form missing")
	}
	master.SetText("master")
	test.Tap(submit)
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("unlock rejected")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("unlock did not finish")
	}
	if secret, err := v.credentialStore().Get(credentialKey(profile, false)); err != nil || secret != "secret" {
		t.Fatalf("shared secret=%q, %v", secret, err)
	}
}
