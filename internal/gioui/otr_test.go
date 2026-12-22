//go:build cgo && !ci

package gioui

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/session"
)

// fakeOTR is a connection with OTR controls and nothing else.
type fakeOTR struct {
	session.Client
	mu       sync.Mutex
	required []string
	ops      []string
	reply    []string
	err      error
}

func (f *fakeOTR) OTRRequire(peer string) {
	f.mu.Lock()
	f.required = append(f.required, peer)
	f.mu.Unlock()
}
func (f *fakeOTR) OTRControl(peer, op, fp string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ops = append(f.ops, op+":"+peer+":"+fp)
	return f.reply, f.err
}
func (f *fakeOTR) OTRLock(peer string) otr.Lock { return otr.LockUnverified }

func TestOTRControlsFollowTheBuild(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	n := a.networks()[0]
	a.selectBuffer(n, "Mira")
	n.Client = &fakeOTR{}
	if got := a.otrControls(n, "Mira"); got != otrBuilt {
		t.Errorf("controls=%v with otrBuilt=%v", got, otrBuilt)
	}
	for _, name := range []string{"#irkki", "Server"} {
		if a.otrControls(n, name) {
			t.Errorf("controls offered in %s", name)
		}
	}
	n.Client = nil
	if a.otrControls(n, "Mira") {
		t.Error("controls offered while offline")
	}
}

func TestOTROperationsAndPadlocks(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	n := a.networks()[0]
	a.selectBuffer(n, "Mira")
	f := &fakeOTR{reply: []string{"Starting OTR with Mira"}}
	n.Client = f
	a.otrOp(n, "Mira", "start", "")
	a.otrVerifyDialog(n, "Mira")
	d := a.dlg
	d.rows[0].ed.SetText("")
	action(t, d, "Verify").run()
	if d.err == "" {
		t.Error("empty fingerprint accepted")
	}
	d.rows[0].ed.SetText("AB CD EF")
	action(t, d, "Verify").run()
	a.mgr.Unlock()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		f.mu.Lock()
		done := len(f.ops) == 2
		f.mu.Unlock()
		if done {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	a.mgr.Lock()
	defer a.mgr.Unlock()
	f.mu.Lock()
	slices.Sort(f.ops) // the two operations run on separate goroutines
	f.mu.Unlock()
	if len(f.required) != 1 || f.required[0] != "Mira" || len(f.ops) != 2 || f.ops[0] != "start:Mira:" || f.ops[1] != "verify:Mira:ABCDEF" {
		t.Fatalf("required=%v ops=%v", f.required, f.ops)
	}
	var notices []string
	for _, e := range n.State.Buffer("Mira").Entries {
		notices = append(notices, e.Text)
	}
	if !strings.Contains(strings.Join(notices, "|"), "[OTR] Starting OTR with Mira") {
		t.Errorf("engine notices missing: %v", notices)
	}
	// Errors are shown too.
	f.mu.Lock()
	f.reply, f.err = nil, errors.New("start OTR and complete negotiation before verifying")
	f.mu.Unlock()
	a.otrOp(n, "Mira", "trust", "")
	a.mgr.Unlock()
	waitFor(t, a, "error notice", func() bool {
		for _, e := range n.State.Buffer("Mira").Entries {
			if strings.Contains(e.Text, "before verifying") {
				return true
			}
		}
		return false
	})
	a.mgr.Lock()

	// The lock comes from the engine through the line, and from the client for our own.
	b := n.State.Buffer("Mira")
	b.Add(core.Entry{Text: "<Mira> hi", At: time.Now(), Lock: otr.LockVerified})
	if a.peerLock(n, "Mira") != otr.LockVerified {
		t.Error("peer lock not read from the latest line")
	}
	if outgoingLock(f, "Mira") != otr.LockUnverified || outgoingLock(f, "#irkki") != otr.LockNone {
		t.Error("outgoing lock")
	}
	for l, want := range map[otr.Lock]string{otr.LockVerified: "encrypted, verified", otr.LockUnverified: "encrypted, not verified", otr.LockPlain: "not encrypted", otr.LockNone: ""} {
		if padlockWords(l) != want {
			t.Errorf("words(%q) = %q", l, padlockWords(l))
		}
	}
	// A client without OTR is refused politely.
	n.Client = nil
	a.otrOp(n, "Mira", "start", "")
}
