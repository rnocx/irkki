//go:build cgo && !ci

package gioui

import (
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/otr"
)

// sessionOTR is a connection that knows the state of its session.
type sessionOTR struct {
	fakeOTR
	lock otr.Lock
}

func (s *sessionOTR) OTRSession(string) (otr.Lock, bool) { return s.lock, true }

// A session we start has no line from the peer yet; the header must still show
// that the conversation went private, and must follow it when it ends.
func TestOTRHeaderShowsTheSessionNotOnlyLines(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	n := a.networks()[0]
	a.selectBuffer(n, "Newcontact")
	f := &sessionOTR{lock: otr.LockUnverified}
	n.Client = f
	if got := a.peerLock(n, "Newcontact"); got != otr.LockUnverified {
		t.Fatalf("lock of a new session = %q", got)
	}
	n.State.Buffer("Newcontact").Add(core.Entry{Text: "<Newcontact> hi", At: time.Now(), Lock: otr.LockUnverified})
	f.lock = otr.LockPlain
	if got := a.peerLock(n, "Newcontact"); got != otr.LockPlain {
		t.Fatalf("lock of an ended session = %q", got)
	}
}
