package otr

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func noWrite(string, string) error { return errors.New("unexpected wire write") }
func TestPendingAndPersistedProtection(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "account")
	a := New(dir)
	a.Require("[Alice]")
	if yes, err := a.Required("{alice}"); !yes || err != nil {
		t.Fatalf("pending alias is unprotected: %v %v", yes, err)
	}
	plain := false
	callback := func() error { plain = true; return nil }
	if _, err := a.Send("{alice}", "secret", 120, noWrite, callback); err == nil || plain {
		t.Fatal("pending start leaked plaintext")
	}
	// Save the requirement even if key generation or negotiation cannot start.
	_, _ = a.Control("start", "[Alice]", "", 120, func(string, string) error { return errors.New("offline") })
	a.Close()
	b := New(dir)
	defer b.Close()
	if _, err := b.Send("{ALICE}", "secret", 120, noWrite, callback); err == nil || plain {
		t.Fatal("reconnect leaked plaintext")
	}
	if _, err := b.Control("stop", "[Alice]", "", 120, noWrite); err != nil {
		t.Fatal(err)
	}
	if yes, err := b.Required("[Alice]"); !yes || err != nil {
		t.Fatal("stop removed requirement")
	}
	if _, err := b.Control("off", "[Alice]", "", 120, noWrite); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Send("[Alice]", "public", 120, noWrite, callback); err != nil || !plain {
		t.Fatalf("explicit off did not allow plaintext: %v", err)
	}
}
func TestPolicyErrorsNeverFallBack(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "account")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "required.json"), []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	a := New(dir)
	defer a.Close()
	called := false
	if _, err := a.Send("alice", "secret", 120, noWrite, func() error { called = true; return nil }); err == nil || called {
		t.Fatal("corrupt policy leaked plaintext")
	}
	if _, err := a.Control("off", "alice", "", 120, noWrite); err == nil {
		t.Fatal("off silently discarded corrupt policy")
	}
}
func TestRejectsSymlinksAndSharedIdentities(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "account")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	a := New(dir)
	defer a.Close()
	if err := a.acquire(); err != nil {
		t.Fatal(err)
	}
	b := New(dir)
	defer b.Close()
	if err := b.acquire(); err == nil {
		t.Fatal("two clients acquired same OTR identity")
	}
	dest := filepath.Join(t.TempDir(), "policy")
	if err := os.WriteFile(dest, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dest, filepath.Join(dir, "required.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := a.policy(); err == nil {
		t.Fatal("policy symlink was followed")
	}
}
func TestPeerValidation(t *testing.T) {
	for _, peer := range []string{"#channel", "&channel", "+channel", "!channel", "Server", "*", "a,b", "a@server", "a\r\nQUIT", "0alice", strings.Repeat("a", 65)} {
		if Peer(peer) {
			t.Fatalf("invalid peer accepted: %q", peer)
		}
	}
	for _, peer := range []string{"Alice", "[alice]", "a-b", "_user"} {
		if !Peer(peer) {
			t.Fatalf("valid peer refused: %q", peer)
		}
	}
}
