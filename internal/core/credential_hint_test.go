package core

import (
	"strings"
	"testing"
)

func TestCredentialHintTracksStoredScope(t *testing.T) {
	saved := Profile{ID: "saved", Backend: "injected-api", Address: "injected-irc.com:443", RememberPassword: true, RememberSSH: true, SSHHost: "user@jump", SSHAuth: "password"}
	if hint := CredentialHint(saved, saved, false); !strings.Contains(hint, "Saved in Keychain") {
		t.Fatal(hint)
	}
	changed := saved
	changed.AccountName = "New display name"
	if !strings.Contains(CredentialHint(saved, changed, false), "Saved in Keychain") {
		t.Fatal("display edit invalidated hint")
	}
	changed.Address = "other.example:443"
	if !strings.Contains(CredentialHint(saved, changed, false), "Connection changed") {
		t.Fatal("stale account hint")
	}
	changed = saved
	changed.SSHHost = "user@other"
	if !strings.Contains(CredentialHint(saved, changed, true), "Connection changed") {
		t.Fatal("stale SSH hint")
	}
	saved.RememberPassword = false
	if CredentialHint(saved, saved, false) != "" {
		t.Fatal("unsaved credential appears stored")
	}
}
