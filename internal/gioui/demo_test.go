//go:build cgo && !ci

package gioui

import (
	"testing"

	"github.com/rnocx/irkki/internal/session"
)

// The demo's profiles carry the addresses of real networks.
func TestDemoNeverConnects(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	n := a.netOf(a.mgr.Network("demo-snoonet"))
	a.connectSaved(n)
	a.connectProfile(n.Profile, "")
	if n.Client != nil || n.Ready || n.Phase() != session.PhaseOffline {
		t.Errorf("demo started a connection: status %q", n.Status)
	}
}
