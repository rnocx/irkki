//go:build libotrng && cgo

package otr

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func legacyAccount(t *testing.T, dir, nick string) *Account {
	t.Helper()
	a := New(dir, nick)
	if err := a.acquire(); err != nil {
		t.Fatal(err)
	}
	d, err := newLegacyDriver(dir, nick)
	if err != nil {
		a.Close()
		t.Fatal(err)
	}
	a.engine = d
	return a
}
func TestPreferV4AndKeepTrustSeparateOnV3Fallback(t *testing.T) {
	da, db := filepath.Join(t.TempDir(), "account"), filepath.Join(t.TempDir(), "account")
	p := &pair{t: t, a: New(da, "alice"), b: New(db, "bob"), received: map[string][]string{}}
	defer func() { p.a.Close(); p.b.Close() }()
	p.control("alice", "start", "")
	p.control("bob", "start", "")
	p.pump()
	afp, bfp := p.fingerprint("alice"), p.fingerprint("bob")
	if len(afp) != 112 || len(bfp) != 112 {
		t.Fatal("v4-capable peers did not prefer v4")
	}
	p.control("alice", "verify", afp)
	p.control("bob", "verify", bfp)
	plain, notices, err := p.a.Receive("bob", "?OTRv3?", 120, p.writer("alice"))
	if err != nil || plain != "" || !strings.Contains(strings.Join(notices, " "), "downgrade ignored") {
		t.Fatal("active v4 accepted v3 downgrade", notices, err)
	}
	if p.fingerprint("alice") != afp {
		t.Fatal("downgrade changed active v4 identity")
	}
	// The same peer now reconnects using a v3-only client and its existing DSA key.
	p.b.Close()
	p.b = legacyAccount(t, db, "bob")
	p.control("alice", "start", "")
	p.control("bob", "start", "")
	p.pump()
	v3fp := p.fingerprint("alice")
	if len(v3fp) != 40 {
		t.Fatal("v3-only peer was not negotiated as v3")
	}
	if err = p.send("alice", "must verify new version"); err == nil {
		t.Fatal("v4 trust was reused for v3")
	}
	if _, err = p.a.Control("verify", "bob", afp, 120, p.writer("alice")); err == nil {
		t.Fatal("v4 fingerprint was accepted for v3")
	}
	p.control("alice", "verify", v3fp)
	p.control("bob", "verify", p.fingerprint("bob"))
	if err = p.send("alice", "v3 fallback message"); err != nil {
		t.Fatal(err)
	}
	p.pump()
	if got := p.received["bob"]; len(got) != 1 || got[0] != "v3 fallback message" {
		t.Fatalf("bad fallback plaintext: %q", got)
	}
}
func TestLegacyInitiatorWithDualVersionResponder(t *testing.T) {
	p := &pair{t: t, a: legacyAccount(t, filepath.Join(t.TempDir(), "account"), "alice"), b: New(filepath.Join(t.TempDir(), "account"), "bob"), received: map[string][]string{}}
	defer p.a.Close()
	defer p.b.Close()
	p.control("alice", "start", "")
	p.control("bob", "start", "")
	p.pump()
	if len(p.fingerprint("alice")) != 40 || len(p.fingerprint("bob")) != 40 {
		t.Fatal("legacy initiator failed to negotiate v3")
	}
}

func TestSameV4IdentityKeepsNicknameTrustSeparateAcrossRekey(t *testing.T) {
	da, db, dr := filepath.Join(t.TempDir(), "account"), filepath.Join(t.TempDir(), "account"), filepath.Join(t.TempDir(), "account")
	accounts := map[string]*Account{"alice": New(da, "alice"), "bob": New(db, "bob")}
	defer func() {
		for _, a := range accounts {
			a.Close()
		}
	}()
	var queue []transit
	writer := func(from string) func(string, string) error {
		return func(to, text string) error { queue = append(queue, transit{from, to, text}); return nil }
	}
	control := func(from, to, op, arg string) []string {
		t.Helper()
		notes, err := accounts[from].Control(op, to, arg, 120, writer(from))
		if err != nil {
			t.Fatalf("%s -> %s %s: %v", from, to, op, err)
		}
		return notes
	}
	pump := func() {
		t.Helper()
		for n := 0; len(queue) > 0; n++ {
			if n > 3000 {
				t.Fatal("handshake did not converge")
			}
			item := queue[0]
			queue = queue[1:]
			if _, _, err := accounts[item.target].Receive(item.from, item.text, 120, writer(item.target)); err != nil {
				t.Fatal(err)
			}
		}
	}
	fingerprint := func(peer string) string {
		t.Helper()
		for _, note := range control("alice", peer, "status", "") {
			if _, fp, ok := strings.Cut(note, "peer fingerprint: "); ok {
				return strings.ReplaceAll(fp, " ", "")
			}
		}
		t.Fatal("missing fingerprint")
		return ""
	}
	send := func(to string) error {
		_, err := accounts["alice"].Send(to, "private", 120, writer("alice"), func() error { t.Fatal("plaintext fallback"); return nil })
		return err
	}
	control("alice", "bob", "start", "")
	control("bob", "alice", "start", "")
	pump()
	bobFP := fingerprint("bob")
	control("alice", "bob", "verify", bobFP)
	// Reuse Bob's v4 identity at another nickname, with independent storage and
	// v3 keys. This must not inherit Bob's explicit nickname-level trust.
	identity, err := os.ReadFile(filepath.Join(db, "identity-v4"))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(dr, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dr, "identity-v4"), identity, 0600); err != nil {
		t.Fatal(err)
	}
	accounts["robert"] = New(dr, "robert")
	control("alice", "robert", "start", "")
	control("robert", "alice", "start", "")
	pump()
	if fingerprint("robert") != bobFP {
		t.Fatal("fixture did not reuse the identity")
	}
	if err = send("robert"); err == nil {
		t.Fatal("another nickname inherited trust")
	}
	if err = send("bob"); err != nil {
		t.Fatal("Bob lost existing trust", err)
	}
	pump()
	control("alice", "bob", "start", "")
	pump()
	if err = send("bob"); err != nil {
		t.Fatal("rekey lost the correct nickname's trust", err)
	}
	pump()
	if err = send("robert"); err == nil {
		t.Fatal("rekey transferred trust to another nickname")
	}
}
