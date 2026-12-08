//go:build (libotr || libotrng) && cgo

package otr

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

type transit struct{ from, target, text string }
type pair struct {
	t        *testing.T
	a, b     *Account
	q        []transit
	received map[string][]string
	wires    []transit
}

func (p *pair) writer(from string) func(string, string) error {
	return func(target, text string) error {
		if len(text) > 120 || !strings.HasPrefix(text, "?OTR") {
			return fmt.Errorf("invalid wire frame: %q", text)
		}
		w := transit{from, target, text}
		p.q = append(p.q, w)
		p.wires = append(p.wires, w)
		return nil
	}
}
func (p *pair) control(who, op, arg string) []string {
	p.t.Helper()
	a, peer := p.a, "bob"
	if who == "bob" {
		a, peer = p.b, "alice"
	}
	notices, err := a.Control(op, peer, arg, 120, p.writer(who))
	if err != nil {
		p.t.Fatalf("%s %s: %v", who, op, err)
	}
	return notices
}
func (p *pair) pump() {
	p.t.Helper()
	for count := 0; len(p.q) > 0; count++ {
		if count > 1000 {
			p.t.Fatal("OTR negotiation did not converge")
		}
		w := p.q[0]
		p.q = p.q[1:]
		dest := p.b
		if w.target == "alice" {
			dest = p.a
		} else if w.target != "bob" {
			p.t.Fatalf("wrong recipient %s", w.target)
		}
		text, _, err := dest.Receive(w.from, w.text, 120, p.writer(w.target))
		if err != nil {
			p.t.Fatalf("receive %s: %v", w.target, err)
		}
		if text != "" {
			p.received[w.target] = append(p.received[w.target], text)
		}
	}
}
func (p *pair) fingerprint(who string) string {
	p.t.Helper()
	ns := p.control(who, "status", "")
	for _, notice := range ns {
		if _, fp, ok := strings.Cut(notice, "peer fingerprint: "); ok {
			return strings.ReplaceAll(fp, " ", "")
		}
	}
	p.t.Fatalf("%s has no peer fingerprint", who)
	return ""
}
func (p *pair) send(who, text string) error {
	a, peer := p.a, "bob"
	if who == "bob" {
		a, peer = p.b, "alice"
	}
	_, err := a.Send(peer, text, 120, p.writer(who), func() error { p.t.Fatal("plaintext callback reached for OTR contact"); return nil })
	return err
}
func TestNativeOTRv3Conversation(t *testing.T) {
	da, db := filepath.Join(t.TempDir(), "alice"), filepath.Join(t.TempDir(), "bob")
	p := &pair{t: t, a: New(da, "alice"), b: New(db, "bob"), received: map[string][]string{}}
	defer func() { p.a.Close(); p.b.Close() }()
	p.control("alice", "start", "")
	p.control("bob", "start", "")
	p.pump()
	afp, bfp := p.fingerprint("alice"), p.fingerprint("bob")
	if err := p.send("alice", "secret"); err == nil {
		t.Fatal("unverified peer accepted")
	}
	if _, err := p.a.Control("verify", "bob", strings.Repeat("0", 40), 120, p.writer("alice")); err == nil {
		t.Fatal("wrong fingerprint trusted")
	}
	p.control("alice", "verify", afp)
	p.control("bob", "verify", bfp)
	text := strings.Repeat("private words 🦊 ", 40)
	if err := p.send("alice", text); err != nil {
		t.Fatal(err)
	}
	p.pump()
	if got := p.received["bob"]; len(got) != 1 || got[0] != text {
		t.Fatalf("bad decrypted message: %q", got)
	}
	if err := p.send("bob", "\x01ACTION waves\x01"); err != nil {
		t.Fatal(err)
	}
	p.pump()
	if got := p.received["alice"]; len(got) != 1 || got[0] != "\x01ACTION waves\x01" {
		t.Fatalf("bad action: %q", got)
	}
	for _, w := range p.wires {
		if strings.Contains(w.text, "private words") || strings.Contains(w.text, "waves") {
			t.Fatal("plaintext on wire")
		}
	}
	// New session keys after reconnect, with identity and verified trust retained.
	p.a.Close()
	p.b.Close()
	p.a, p.b = New(da, "alice"), New(db, "bob")
	if err := p.send("alice", "blocked after reconnect"); err == nil {
		t.Fatal("send without new AKE succeeded")
	}
	p.control("alice", "start", "")
	p.control("bob", "start", "")
	p.pump()
	if p.fingerprint("alice") != afp || p.fingerprint("bob") != bfp {
		t.Fatal("identity changed on reconnect")
	}
	if err := p.send("alice", "verified after reconnect"); err != nil {
		t.Fatal(err)
	}
	p.pump()
	p.control("alice", "stop", "")
	p.pump()
	if err := p.send("bob", "blocked after remote stop"); err == nil {
		t.Fatal("remote disconnect allowed send")
	}
	if yes, err := p.a.Required("bob"); !yes || err != nil {
		t.Fatal("local stop lost protection")
	}
	p.control("alice", "off", "")
	if yes, err := p.a.Required("bob"); yes || err != nil {
		t.Fatal("explicit off did not remove protection")
	}
}
func TestChangedFingerprintAndMalformedMessages(t *testing.T) {
	p := &pair{t: t, a: New(filepath.Join(t.TempDir(), "account"), "alice"), b: New(filepath.Join(t.TempDir(), "account"), "bob"), received: map[string][]string{}}
	defer func() { p.a.Close(); p.b.Close() }()
	p.control("alice", "start", "")
	p.control("bob", "start", "")
	p.pump()
	fp := p.fingerprint("alice")
	p.control("alice", "verify", fp)
	// The same nickname now has a different identity. Trust must not transfer.
	p.b.Close()
	p.b = New(filepath.Join(t.TempDir(), "account"), "bob")
	p.control("alice", "start", "")
	p.control("bob", "start", "")
	p.pump()
	if p.fingerprint("alice") == fp {
		t.Fatal("new identity reused fingerprint")
	}
	if err := p.send("alice", "must stay private"); err == nil {
		t.Fatal("changed key inherited trust")
	}
	for _, text := range []string{"?OTR:invalid.", "?OTR|ffffffff|ffffffff,1,1,invalid,", "?OTRv2?"} {
		plain, _, _ := p.a.Receive("bob", text, 120, p.writer("alice"))
		if plain != "" {
			t.Fatal("malformed or v2 message produced plaintext")
		}
	}
	if err := p.a.Rename("bob", "robert"); err != nil {
		t.Fatal(err)
	}
	if yes, err := p.a.Required("robert"); !yes || err != nil {
		t.Fatal("nick change lost protection")
	}
}

// When someone asks for an encrypted conversation the other side accepts on its
// own. Waiting for /otr start left the person who asked with a handshake that
// never finished.
func TestIncomingRequestIsAcceptedWithoutACommand(t *testing.T) {
	da, db := filepath.Join(t.TempDir(), "alice"), filepath.Join(t.TempDir(), "bob")
	p := &pair{t: t, a: New(da, "alice"), b: New(db, "bob"), received: map[string][]string{}}
	defer func() { p.a.Close(); p.b.Close() }()
	if on, _ := p.b.Required("alice"); on {
		t.Fatal("bob required encryption before anyone asked")
	}
	p.control("alice", "start", "") // bob never runs /otr start
	p.pump()
	if on, err := p.b.Required("alice"); err != nil || !on {
		t.Fatalf("bob did not take up the request: %v %v", on, err)
	}
	if afp, bfp := p.fingerprint("alice"), p.fingerprint("bob"); afp == "" || bfp == "" {
		t.Fatal("handshake did not finish on both sides")
	}
	if err := p.send("bob", "hello"); err == nil {
		t.Fatal("an unverified session let plaintext-or-ciphertext through unchecked")
	}
}

// Only a real request starts protection. A stray error line, or an unusable
// nickname, must not put someone on the required list.
func TestStrayOTRTextDoesNotRequireEncryption(t *testing.T) {
	p := &pair{t: t, a: New(filepath.Join(t.TempDir(), "alice"), "alice"), b: New(filepath.Join(t.TempDir(), "bob"), "bob"), received: map[string][]string{}}
	defer func() { p.a.Close(); p.b.Close() }()
	for _, frame := range []string{"?OTR Error: not for you", "hello"} {
		if _, _, err := p.a.Receive("bob", frame, 120, p.writer("alice")); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := p.a.Receive("bad nick!", "?OTRv3?", 120, p.writer("alice")); err != nil {
		t.Fatal(err)
	}
	if on, _ := p.a.Required("bob"); on {
		t.Fatal("stray text made the contact required")
	}
	if len(p.q) != 0 {
		t.Fatalf("answered something that wasn't a request: %v", p.q)
	}
}
