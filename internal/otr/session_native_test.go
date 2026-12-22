//go:build libotr && cgo

package otr

import (
	"path/filepath"
	"testing"
	"time"
)

func newPair(t *testing.T) *pair {
	p := &pair{t: t, a: New(filepath.Join(t.TempDir(), "alice"), "alice"), b: New(filepath.Join(t.TempDir(), "bob"), "bob"), received: map[string][]string{}}
	t.Cleanup(func() { p.a.Close(); p.b.Close() })
	return p
}

// A session we start has no chat line in it, so its state has to be readable
// from the account for a frontend to show it at all.
func TestSessionStateFollowsAStartWeInitiate(t *testing.T) {
	p := newPair(t)
	state := func(want Lock) {
		t.Helper()
		if got, known := p.a.Session("Bob"); !known || got != want {
			t.Fatalf("session = %q known=%v, want %q", got, known, want)
		}
	}
	if _, known := p.a.Session("bob"); known {
		t.Fatal("state known before anything happened")
	}
	p.control("alice", "start", "")
	state(LockPlain)
	p.pump()
	state(LockUnverified)
	// Showing the state must not be what lets /otr trust through.
	shown := p.a.shown["bob"]
	delete(p.a.shown, "bob")
	p.a.mu.Lock()
	p.a.noteSession("bob")
	p.a.mu.Unlock()
	if p.a.shown["bob"] != "" {
		t.Fatal("reading the state marked the fingerprint as shown")
	}
	p.a.shown["bob"] = shown
	p.control("alice", "trust", "")
	state(LockVerified)
	p.control("alice", "stop", "")
	state(LockPlain)
	p.control("alice", "off", "")
	state(LockNone)
}

// A request nobody answered must not make us ignore theirs later: the one that
// only one side answers is for two requests that crossed on the wire.
func TestUnansweredStartDoesNotSwallowALaterRequest(t *testing.T) {
	p := newPair(t)
	p.control("alice", "start", "")
	p.q = nil // bob never got it
	p.a.mu.Lock()
	p.a.started["bob"] = time.Now().Add(-2 * crossWindow)
	p.a.mu.Unlock()
	p.control("bob", "start", "")
	p.pump()
	p.fingerprint("alice")
	p.fingerprint("bob")
}
