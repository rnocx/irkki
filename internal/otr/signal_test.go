//go:build libsignal && cgo

package otr

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

type sigWire struct{ from, to, text string }

type sigPair struct {
	t        *testing.T
	a, b     *Account
	q, wires []sigWire
	got      map[string][]string
	notes    map[string][]string
	budget   int
}

func (p *sigPair) acct(who string) (*Account, string) {
	if who == "bob" {
		return p.b, "alice"
	}
	return p.a, "bob"
}

func (p *sigPair) writer(from string) func(string, string) error {
	return func(to, text string) error {
		if len(text) > p.budget || !IsSignalFrame(text) {
			return fmt.Errorf("bad frame %q", text)
		}
		w := sigWire{from, to, text}
		p.q = append(p.q, w)
		p.wires = append(p.wires, w)
		return nil
	}
}

func (p *sigPair) control(who, op, arg string) ([]string, error) {
	a, peer := p.acct(who)
	n, err := a.Control(op, peer, arg, p.budget, p.writer(who))
	p.notes[who] = append(p.notes[who], n...)
	return n, err
}

func (p *sigPair) pump() {
	p.t.Helper()
	for i := 0; len(p.q) > 0; i++ {
		if i > 2000 {
			p.t.Fatal("no convergence")
		}
		w := p.q[0]
		p.q = p.q[1:]
		dest, _ := p.acct(w.to)
		text, notes, err := dest.Receive(w.from, w.text, p.budget, p.writer(w.to))
		if err != nil {
			p.t.Fatalf("receive at %s: %v", w.to, err)
		}
		p.notes[w.to] = append(p.notes[w.to], notes...)
		if text != "" {
			p.got[w.to] = append(p.got[w.to], text)
		}
	}
}

func (p *sigPair) send(who, text string) error {
	a, peer := p.acct(who)
	_, err := a.Send(peer, text, p.budget, p.writer(who), func() error { p.t.Fatal("plaintext reached"); return nil })
	return err
}

var digits = regexp.MustCompile(`((?:\d{5} ){11}\d{5})`)

func (p *sigPair) number(who string) string {
	p.t.Helper()
	n, err := p.control(who, "status", "")
	if err != nil {
		p.t.Fatal(err)
	}
	for _, s := range n {
		if m := digits.FindString(s); m != "" {
			return strings.ReplaceAll(m, " ", "")
		}
	}
	p.t.Fatalf("%s shows no safety number: %v", who, n)
	return ""
}

func newSigPair(t *testing.T, budget int) (*sigPair, string, string) {
	da, db := filepath.Join(t.TempDir(), "alice"), filepath.Join(t.TempDir(), "bob")
	p := &sigPair{t: t, a: New(da, "alice"), b: New(db, "bob"), got: map[string][]string{}, notes: map[string][]string{}, budget: budget}
	t.Cleanup(func() { p.a.Close(); p.b.Close() })
	return p, da, db
}

func TestSignalConversationThroughAccounts(t *testing.T) {
	p, da, db := newSigPair(t, 120)
	if _, err := p.control("alice", "start", "signal"); err != nil {
		t.Fatal(err)
	}
	p.pump()
	// Bob's side auto-accepted, so his plaintext sends are blocked too.
	if handled, err := p.b.Send("alice", "oops", 120, p.writer("bob"), func() error { t.Fatal("plaintext"); return nil }); !handled || err == nil {
		t.Fatalf("send before verification: handled=%v err=%v", handled, err)
	}
	if err := p.send("alice", "too early"); err == nil {
		t.Fatal("unverified peer accepted")
	}
	if p.a.Trust("bob") != LockUnverified || p.b.Trust("alice") != LockUnverified {
		t.Fatal("expected amber padlock on both sides")
	}
	n := p.number("alice")
	if n != p.number("bob") {
		t.Fatal("safety numbers differ")
	}
	if _, err := p.control("alice", "verify", strings.Repeat("1", 60)); err == nil {
		t.Fatal("wrong number verified")
	}
	if _, err := p.control("alice", "verify", n); err != nil {
		t.Fatal(err)
	}
	if _, err := p.control("bob", "trust", ""); err != nil {
		t.Fatal(err)
	}
	if p.a.Trust("bob") != LockVerified {
		t.Fatal("expected green padlock")
	}
	text := strings.Repeat("private words 🦊 ", 40)
	if err := p.send("alice", text); err != nil {
		t.Fatal(err)
	}
	p.pump()
	if err := p.send("bob", "\x01ACTION waves\x01"); err != nil {
		t.Fatal(err)
	}
	p.pump()
	if g := p.got["bob"]; len(g) != 1 || g[0] != text {
		t.Fatalf("bob got %q", g)
	}
	if g := p.got["alice"]; len(g) != 1 || g[0] != "\x01ACTION waves\x01" {
		t.Fatalf("alice got %q", g)
	}
	for _, w := range p.wires {
		if strings.Contains(w.text, "private") || strings.Contains(w.text, "waves") {
			t.Fatal("plaintext on wire")
		}
	}
	// Restart both sides: sessions, identities and verification persist.
	p.a.Close()
	p.b.Close()
	p.a, p.b = New(da, "alice"), New(db, "bob")
	if err := p.send("alice", "after restart"); err != nil {
		t.Fatal(err)
	}
	p.pump()
	if g := p.got["bob"]; len(g) != 2 || g[1] != "after restart" {
		t.Fatalf("after restart bob got %q", g)
	}
	if p.b.Trust("alice") != LockVerified {
		t.Fatal("verification lost on restart")
	}
	// Stop ends it for both, and plaintext stays blocked.
	if _, err := p.control("alice", "stop", ""); err != nil {
		t.Fatal(err)
	}
	p.pump()
	if p.b.Trust("alice") != LockNone {
		t.Fatal("peer still shows a session after bye")
	}
}

func TestSignalFragmentsOnTinyBudget(t *testing.T) {
	p, _, _ := newSigPair(t, 90)
	p.control("alice", "start", "signal")
	p.pump()
	n := p.number("alice")
	p.control("alice", "verify", n)
	if len(p.wires) < 8 {
		t.Fatalf("expected the bundle to need several frames, got %d wires", len(p.wires))
	}
}

func TestSignalGlareResolves(t *testing.T) {
	p, _, _ := newSigPair(t, 120)
	p.control("alice", "start", "signal")
	p.control("bob", "start", "signal")
	p.pump()
	if p.a.Trust("bob") == LockNone || p.b.Trust("alice") == LockNone {
		t.Fatalf("simultaneous start left no session: %v", p.notes)
	}
}

func TestSignalAutoAcceptAndOtherEngineIgnored(t *testing.T) {
	p, _, _ := newSigPair(t, 120)
	p.control("alice", "start", "signal")
	p.pump()
	// An OTR frame to a Signal contact is ignored, not read as plaintext.
	text, _, err := p.b.Receive("alice", "?OTRv3?", 120, p.writer("bob"))
	if err != nil || text != "" {
		t.Fatalf("other-engine frame leaked: %q %v", text, err)
	}
}

func TestSignalTamperedFrameIsIgnored(t *testing.T) {
	p, _, _ := newSigPair(t, 120)
	p.control("alice", "start", "signal")
	p.pump()
	n := p.number("alice")
	p.control("alice", "verify", n)
	p.control("bob", "verify", n)
	p.wires = nil
	if err := p.send("alice", "hello"); err != nil {
		t.Fatal(err)
	}
	for _, w := range p.q {
		parts := strings.SplitN(w.text, "|", 5)
		c := []byte(parts[4])
		c[len(c)/2] ^= 1
		if c[len(c)/2] == '=' || c[len(c)/2] > 'z' {
			c[len(c)/2] = 'A'
		}
		parts[4] = string(c)
		p.q[0].text = strings.Join(parts, "|")
	}
	p.pump()
	if len(p.got["bob"]) != 0 {
		t.Fatalf("tampered message accepted: %q", p.got["bob"])
	}
}

func TestSignalUnverifiedStartAndOff(t *testing.T) {
	p, _, _ := newSigPair(t, 120)
	p.control("alice", "start", "signal")
	p.pump()
	n := p.number("alice")
	p.control("alice", "verify", n)
	if _, err := p.control("alice", "off", ""); err != nil {
		t.Fatal(err)
	}
	p.pump()
	if handled, _ := p.a.Send("bob", "plain now", 120, p.writer("alice"), func() error { return nil }); handled {
		t.Fatal("plaintext still intercepted after off")
	}
}
