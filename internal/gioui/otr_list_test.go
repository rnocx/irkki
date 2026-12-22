//go:build cgo && !ci

package gioui

import (
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/core"

	"github.com/rnocx/irkki/internal/otr"
)

// The buffer list marks encrypted private conversations, from the connection's
// session state alone.
func TestBufferListPadlock(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	n := a.networks()[0]
	a.demoOTR = true
	f := &sessionOTR{}
	n.Client = f
	for lock, want := range map[otr.Lock]otr.Lock{
		otr.LockNone: otr.LockNone, otr.LockPlain: otr.LockNone,
		otr.LockUnverified: otr.LockUnverified, otr.LockVerified: otr.LockVerified,
	} {
		f.lock = lock
		if got := a.bufferLock(n, "Mira"); got != want {
			t.Errorf("session %q: list padlock %q, want %q", lock, got, want)
		}
	}
	for _, name := range []string{"#irkki", "Server"} {
		if got := a.bufferLock(n, name); got != otr.LockNone {
			t.Errorf("%s has a padlock %q", name, got)
		}
	}
	// Old locked lines don't keep a lock on the list once nothing knows of a
	// session, as after a restart.
	n.Client = demoOTRClient{}
	if got := a.bufferLock(n, "Emma"); got != otr.LockNone {
		t.Errorf("unknown session has a padlock %q", got)
	}
	n.Client = nil
	if got := a.bufferLock(n, "Mira"); got != otr.LockNone {
		t.Errorf("a disconnected network has a padlock %q", got)
	}
}

// On a WeeChat relay a typed /otr is for WeeChat, never for Irkki or a script.
func TestOTRCommandOnWeeChatIsNotIrkkis(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	n := a.netOf(a.mgr.Add(core.Profile{ID: "weechat", Name: "Laptop", Backend: "weechat"}))
	a.selectBuffer(n, "bob")
	a.submit("/otr start")
	es := n.State.Buffer("bob").Entries
	if len(es) == 0 || !strings.Contains(es[len(es)-1].Text, "[OTR] not connected") {
		t.Fatalf("entries = %v", es)
	}
	if a.otrControls(n, "bob") {
		t.Fatal("WeeChat is offered Start OTR")
	}
}
