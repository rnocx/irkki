//go:build libsignal

package signalproto

import (
	"bytes"
	"testing"
)

// handshake runs the whole exchange between two fresh identities: bob offers a
// bundle, alice builds a session from it and sends the first message, bob
// answers, and a few more go each way.
func handshake(t *testing.T) (alice, bob *State) {
	t.Helper()
	alice, err := New()
	if err != nil {
		t.Fatal(err)
	}
	bob, err = New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { alice.Close(); bob.Close() })
	bundle, err := bob.Bundle()
	if err != nil {
		t.Fatal(err)
	}
	if err := alice.Accept("bob", bundle); err != nil {
		t.Fatal(err)
	}
	kind, ct, err := alice.Encrypt("bob", []byte("hello bob"))
	if err != nil || kind != KindFirst {
		t.Fatalf("first message: kind %d err %v", kind, err)
	}
	got, err := bob.Decrypt("alice", kind, ct)
	if err != nil || string(got) != "hello bob" {
		t.Fatalf("bob read %q, %v", got, err)
	}
	return alice, bob
}

func TestPQXDHHandshakeAndConversation(t *testing.T) {
	alice, bob := handshake(t)
	kind, ct, err := bob.Encrypt("alice", []byte("hi alice"))
	if err != nil || kind != KindMessage {
		t.Fatalf("reply: kind %d err %v", kind, err)
	}
	got, err := alice.Decrypt("bob", kind, ct)
	if err != nil || string(got) != "hi alice" {
		t.Fatalf("alice read %q, %v", got, err)
	}
	for i := range 5 {
		for _, side := range []struct {
			from, to *State
			fromName string
		}{{alice, bob, "bob"}, {bob, alice, "alice"}} {
			msg := []byte{byte('a' + i), 'x'}
			kind, ct, err := side.from.Encrypt(side.fromName, msg)
			if err != nil {
				t.Fatal(err)
			}
			peer := "alice"
			if side.fromName == "alice" {
				peer = "bob"
			}
			got, err := side.to.Decrypt(peer, kind, ct)
			if err != nil || !bytes.Equal(got, msg) {
				t.Fatalf("round %d: %q, %v", i, got, err)
			}
		}
	}
}

func TestSafetyNumbersMatchOnBothSides(t *testing.T) {
	alice, bob := handshake(t)
	a, err := alice.SafetyNumber("bob")
	if err != nil {
		t.Fatal(err)
	}
	b, err := bob.SafetyNumber("alice")
	if err != nil {
		t.Fatal(err)
	}
	if a != b || len(a) != 60 {
		t.Fatalf("alice sees %q, bob sees %q", a, b)
	}
}

func TestStateSurvivesSaveAndLoad(t *testing.T) {
	alice, bob := handshake(t)
	blob, err := bob.Save()
	if err != nil {
		t.Fatal(err)
	}
	restored, err := Load(blob)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	if !restored.HasSession("alice") {
		t.Fatal("session lost")
	}
	kind, ct, err := alice.Encrypt("bob", []byte("after restart"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := restored.Decrypt("alice", kind, ct)
	if err != nil || string(got) != "after restart" {
		t.Fatalf("restored state read %q, %v", got, err)
	}
	if _, err := Load([]byte("garbage")); err == nil {
		t.Fatal("garbage was accepted")
	}
	if _, err := Load(blob[:len(blob)/2]); err == nil {
		t.Fatal("a truncated state was accepted")
	}
}

func TestChangedIdentityIsRefusedUntilForgotten(t *testing.T) {
	alice, bob := handshake(t)
	_ = bob
	impostor, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer impostor.Close()
	bundle, err := impostor.Bundle()
	if err != nil {
		t.Fatal(err)
	}
	if err := alice.Accept("bob", bundle); err == nil {
		t.Fatal("a different identity under the same name was accepted")
	}
	alice.ForgetIdentity("bob")
	if err := alice.Accept("bob", bundle); err != nil {
		t.Fatalf("after forgetting the old identity: %v", err)
	}
}

func TestTamperedMessageIsRejected(t *testing.T) {
	alice, bob := handshake(t)
	kind, ct, err := bob.Encrypt("alice", []byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	ct[len(ct)/2] ^= 0x40
	if _, err := alice.Decrypt("bob", kind, ct); err == nil {
		t.Fatal("a modified message decrypted")
	}
}

func TestBundleReplayCannotStartTwoSessions(t *testing.T) {
	alice, bob := handshake(t)
	_ = alice
	// A prekey is one-time. Sending the first message again must not open a
	// second session or decrypt twice.
	carol, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer carol.Close()
	bundle, err := bob.Bundle()
	if err != nil {
		t.Fatal(err)
	}
	if err := carol.Accept("bob", bundle); err != nil {
		t.Fatal(err)
	}
	kind, ct, err := carol.Encrypt("bob", []byte("one"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bob.Decrypt("carol", kind, ct); err != nil {
		t.Fatal(err)
	}
	if _, err := bob.Decrypt("carol", kind, ct); err == nil {
		t.Fatal("a replayed first message decrypted again")
	}
}
