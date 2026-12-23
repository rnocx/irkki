//go:build cgo && !ci && libotr

package gioui

import (
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/rnocx/irkki/internal/otr"
)

// accountOTR is a connection over a real account.
type accountOTR struct {
	fakeOTR
	acct *otr.Account
}

func (c *accountOTR) OTRSession(peer string) (otr.Lock, bool) { return c.acct.Session(peer) }

// The peer ending a session adds no line, yet the window is asked for a new
// frame, and that frame's header and padlocks see the change.
func TestPeerEndingTheSessionRefreshesTheWindow(t *testing.T) {
	a := demoApp(t)
	var frames atomic.Int32
	a.mgr.Notify = func() { frames.Add(1) }
	defer a.unwatchOTR()

	us, them := otr.New(filepath.Join(t.TempDir(), "us"), "alex"), otr.New(filepath.Join(t.TempDir(), "them"), "mira")
	defer us.Close()
	defer them.Close()
	var queue []func() error
	var toThem, toUs func(string, string) error
	toThem = func(_, text string) error {
		queue = append(queue, func() error { _, _, err := them.Receive("alex", text, 400, toUs); return err })
		return nil
	}
	toUs = func(_, text string) error {
		queue = append(queue, func() error { _, _, err := us.Receive("mira", text, 400, toThem); return err })
		return nil
	}
	pump := func() {
		t.Helper()
		for i := 0; len(queue) > 0; i++ {
			f := queue[0]
			queue = queue[1:]
			if err := f(); err != nil || i > 500 {
				t.Fatal(err)
			}
		}
	}

	a.mgr.Lock()
	a.demoOTR = true
	n := a.networks()[0]
	a.selectBuffer(n, "Mira")
	n.Client = &accountOTR{acct: us}
	a.mgr.Unlock()
	state := func() (header, list otr.Lock) {
		a.mgr.Lock()
		defer a.mgr.Unlock()
		return a.peerLock(n, "Mira"), a.bufferLock(n, "Mira")
	}

	if _, err := us.Control("start", "mira", "", 400, toThem); err != nil {
		t.Fatal(err)
	}
	pump()
	if h, l := state(); h != otr.LockUnverified || l != otr.LockUnverified {
		t.Fatalf("after the key exchange: header %q, list %q", h, l)
	}
	before := frames.Load()
	if _, err := them.Control("stop", "alex", "", 400, toUs); err != nil {
		t.Fatal(err)
	}
	pump()
	if frames.Load() == before {
		t.Fatal("no new frame was asked for when the peer ended the session")
	}
	if h, l := state(); h != otr.LockPlain || l != otr.LockNone {
		t.Errorf("after the peer left: header %q, list %q", h, l)
	}
}
