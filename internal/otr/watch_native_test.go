//go:build libotr && cgo

package otr

import (
	"sync/atomic"
	"testing"
)

// The peer ending a session shows no line of its own, so watchers must hear of
// it, and of nothing when nothing changed.
func TestWatchFollowsTheSession(t *testing.T) {
	p := newPair(t)
	var n atomic.Int32
	defer Watch(func() { n.Add(1) })()
	changed := func(what string, f func()) {
		t.Helper()
		before := n.Load()
		f()
		if n.Load() == before {
			t.Errorf("%s: watchers not told", what)
		}
	}
	changed("start and key exchange", func() { p.control("alice", "start", ""); p.pump() })
	before := n.Load()
	p.control("alice", "status", "")
	if err := p.a.Poll(p.writer("alice")); err != nil {
		t.Fatal(err)
	}
	if n.Load() != before {
		t.Error("watchers told with nothing changed")
	}
	changed("verify", func() { p.control("alice", "status", ""); p.control("alice", "trust", "") })
	changed("peer ends the session", func() { p.control("bob", "stop", ""); p.pump() })
	if got, _ := p.a.Session("bob"); got != LockPlain {
		t.Errorf("after the peer left, session = %q", got)
	}
	changed("start again", func() { p.control("alice", "start", ""); p.pump() })
	changed("close", func() { p.a.Close() })
}
