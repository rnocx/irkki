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
	// After stop the chat still goes out, as plaintext the UI marks unencrypted.
	plain = false
	if handled, err := b.Send("[Alice]", "after stop", 120, noWrite, callback); err != nil || handled || !plain {
		t.Fatalf("stop did not let plaintext through: handled=%v err=%v sent=%v", handled, err, plain)
	}
	if !b.Stopped("[Alice]") {
		t.Fatal("stopped state not reported, so the line would not be marked")
	}
	// Notices and raw lines use Required, which stop leaves untouched.
	if yes, _ := b.Required("[Alice]"); !yes {
		t.Fatal("stop opened the side channels")
	}
	// Starting again goes back to encrypted-only.
	_, _ = b.Control("start", "[Alice]", "", 120, func(string, string) error { return errors.New("offline") })
	plain = false
	if _, err := b.Send("[Alice]", "after restart", 120, noWrite, callback); err == nil || plain || b.Stopped("[Alice]") {
		t.Fatal("start did not make plaintext blocked again")
	}
	if _, err := b.Control("stop", "[Alice]", "", 120, noWrite); err != nil {
		t.Fatal(err)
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

type scriptedDriver struct {
	ran  []string
	next []packet
}

func (d *scriptedDriver) run(op, peer, text string, budget int) ([]packet, error) {
	d.ran = append(d.ran, op+" "+text)
	out := d.next
	d.next = nil
	return out, nil
}
func (d *scriptedDriver) close() {}

// trust verifies the fingerprint last shown for that peer, and only that one.
func TestTrustVerifiesTheFingerprintLastShown(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "otr")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	a := New(dir, "me")
	defer a.Close()
	d := &scriptedDriver{}
	a.engine = d
	noWrite := func(string, string) error { return nil }
	if _, err := a.Control("trust", "bob", "", 400, noWrite); err == nil || !strings.Contains(err.Error(), "no peer fingerprint") {
		t.Fatalf("trusted before anything was shown: %v", err)
	}
	if _, err := a.Control("trust", "bob", "AAAA", 400, noWrite); err == nil {
		t.Fatal("trust accepted a typed fingerprint")
	}
	d.next = []packet{{kind: 3, text: "OTRv3 with bob: UNVERIFIED (sending blocked; verify out of band); peer fingerprint: 0777365E 0C0EFB26 528009AD 78A31E2D A8783455"}}
	if _, err := a.Control("status", "bob", "", 400, noWrite); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Control("trust", "Bob", "", 400, noWrite); err != nil {
		t.Fatal(err)
	}
	if got := d.ran[len(d.ran)-1]; got != "verify 0777365E0C0EFB26528009AD78A31E2DA8783455" {
		t.Fatalf("engine was asked %q", got)
	}
	if _, err := a.Control("trust", "carol", "", 400, noWrite); err == nil {
		t.Fatal("bob's fingerprint was reused for carol")
	}
}
