package core

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/rnocx/irkki/internal/credentials"
)

func TestPrepareCredentialsAgainstEncryptedFile(t *testing.T) {
	v := credentials.NewVault(filepath.Join(t.TempDir(), "c.enc"))
	v.SetKDF(credentials.KDF{Time: 1, Memory: 8, Threads: 1})
	if err := v.Create("pw"); err != nil {
		t.Fatal(err)
	}
	p := Profile{ID: "p1", Address: "irc.example.org:6697", SASLUser: "al", RememberPassword: true}
	secret := "s3cret"
	if err := PrepareCredentials(v, Profile{}, &p, &secret, false); err != nil {
		t.Fatal(err)
	}
	if got, err := v.Get(CredentialKey(p, false)); err != nil || got != "s3cret" {
		t.Fatalf("stored %q, %v", got, err)
	}
	// Reusing it later: blank field, same destination.
	blank := ""
	if err := PrepareCredentials(v, p, &p, &blank, true); err != nil || blank != "s3cret" {
		t.Fatalf("reuse = %q, %v", blank, err)
	}
	// Moving the profile to another server drops the old secret.
	moved := p
	moved.Address = "irc.other.net:6697"
	again := "s3cret"
	if err := PrepareCredentials(v, p, &moved, &again, false); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Get(CredentialKey(p, false)); !errors.Is(err, credentials.ErrNotFound) {
		t.Errorf("old secret kept: %v", err)
	}
	// A locked file surfaces as ErrLocked so the UI can ask for the password.
	v.Lock()
	next := "x"
	if err := PrepareCredentials(v, Profile{}, &Profile{ID: "p2", Address: "a:1", SASLUser: "u", RememberPassword: true}, &next, false); !errors.Is(err, credentials.ErrLocked) {
		t.Errorf("locked save = %v", err)
	}
	blank = ""
	if err := PrepareCredentials(v, moved, &moved, &blank, true); !errors.Is(err, credentials.ErrLocked) {
		t.Errorf("locked reuse = %v", err)
	}
}
