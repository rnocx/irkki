package session

import (
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/core"
)

func TestPhaseAndListedFollowTheConnection(t *testing.T) {
	srv := newFakeServer(t, "")
	m := NewManager()
	t.Cleanup(m.Shutdown)
	m.Lock()
	n := m.Add(testProfile(srv))
	if n.Phase() != PhaseOffline || n.Listed() {
		t.Fatalf("a saved profile must be offline and unlisted, got %v listed=%v", n.Phase(), n.Listed())
	}
	m.Connect(testProfile(srv), "", "")
	if n.Phase() != PhaseConnecting || !n.Listed() {
		t.Fatalf("dialing must be listed, got %v", n.Phase())
	}
	m.Unlock()
	waitFor(t, m, "ready", func() bool { return n.Ready })
	m.Lock()
	if n.Phase() != PhaseConnected || !n.Listed() {
		t.Fatalf("connected: %v", n.Phase())
	}
	n.UserDisconnect()
	if n.Phase() != PhaseOffline || n.Listed() {
		t.Fatalf("a user disconnect must unlist, got %v", n.Phase())
	}
	m.Unlock()
}

func TestDropWithRetryStaysListedAndNoRetryLeaves(t *testing.T) {
	m := NewManager()
	t.Cleanup(m.Shutdown)
	m.Lock()
	defer m.Unlock()
	n := m.Add(core.Profile{ID: "r", Name: "R", Address: "127.0.0.1:1", Nick: "x", Reconnect: true})
	n.cancel = func() {}
	n.Gen = 3
	n.lost(3, errString("boom"))
	if n.Phase() != PhaseReconnecting || !n.Listed() {
		t.Fatalf("auto-reconnect must stay listed, got %v", n.Phase())
	}
	n.UserDisconnect()
	if n.Listed() {
		t.Fatal("disconnecting during the retry wait must unlist")
	}
	off := m.Add(core.Profile{ID: "o", Name: "O", Address: "127.0.0.1:1", Nick: "x"})
	off.Gen = 5
	off.lost(5, errString("boom"))
	if off.Listed() || off.Phase() != PhaseOffline {
		t.Fatalf("a drop with reconnect off must unlist, got %v", off.Phase())
	}
}

func TestChildrenFollowParent(t *testing.T) {
	m := NewManager()
	t.Cleanup(m.Shutdown)
	m.Lock()
	defer m.Unlock()
	parent := m.Add(core.Profile{ID: "p", Name: "P", Address: "x:1", Nick: "x"})
	child := m.Add(core.Profile{ID: "p/1", Name: "P / one", Address: "x:1", Nick: "x"})
	child.Parent = parent
	if child.Listed() {
		t.Fatal("child of an offline parent is unlisted")
	}
	parent.cancel = func() {}
	if !child.Listed() {
		t.Fatal("child of a live parent is listed")
	}
	child.UserDisconnect()
	if child.Listed() || !parent.Listed() {
		t.Fatal("disconnecting a child unlists only it")
	}
	parent.Disconnect()
	if child.userOff {
		t.Fatal("a parent drop must clear the child's user-off mark so it returns with the parent")
	}
}

type errString string

func (e errString) Error() string { return string(e) }

// A profile's transport settings (CA file, bind address, SSH) reach the dial:
// a bad CA path stops the connection before any socket is opened.
func TestDialUsesProfileTransport(t *testing.T) {
	for name, p := range map[string]core.Profile{
		"ca":   {CAFile: "/nonexistent/ca.pem"},
		"bind": {BindAddress: "no-such-iface0", DisableTLS: true},
	} {
		m := NewManager()
		t.Cleanup(m.Shutdown)
		p.ID, p.Name, p.Address, p.Nick = name, name, "127.0.0.1:1", "x"
		m.Lock()
		n := m.Connect(p, "", "")
		m.Unlock()
		waitFor(t, m, name+" failure", func() bool { return n.Phase() == PhaseOffline })
		m.Lock()
		got := entries(n, "Server")
		m.Unlock()
		if want := map[string]string{"ca": "ca.pem", "bind": "no-such-iface0"}[name]; !strings.Contains(got, want) {
			t.Errorf("%s: the transport error should name %q: %s", name, want, got)
		}
	}
}

func TestCancelRetryKeepsTheNetworkListedAndResumeContinues(t *testing.T) {
	m := NewManager()
	t.Cleanup(m.Shutdown)
	m.Lock()
	defer m.Unlock()
	n := m.Add(core.Profile{ID: "r", Name: "R", Address: "127.0.0.1:1", Nick: "x", Reconnect: true})
	if n.CancelRetry() || n.ResumeRetry() || n.RetryPaused() {
		t.Fatal("nothing to cancel or resume before a drop")
	}
	n.cancel = func() {}
	n.Gen = 3
	n.lost(3, errString("boom"))
	attempts := n.Retry.Attempts
	if !n.CancelRetry() {
		t.Fatal("a pending retry must cancel")
	}
	if n.Phase() != PhaseOffline || !n.Listed() || !n.RetryPaused() || !strings.Contains(n.Status, "retry canceled") {
		t.Fatalf("paused: phase=%v listed=%v paused=%v status=%q", n.Phase(), n.Listed(), n.RetryPaused(), n.Status)
	}
	if n.CancelRetry() {
		t.Error("cancelling twice")
	}
	if !n.ResumeRetry() {
		t.Fatal("resume must continue")
	}
	if n.Phase() != PhaseReconnecting || n.RetryPaused() || n.Retry.Attempts != attempts {
		t.Fatalf("resumed: phase=%v paused=%v attempts %d->%d", n.Phase(), n.RetryPaused(), attempts, n.Retry.Attempts)
	}
	n.CancelRetry()
	n.UserDisconnect()
	if n.Listed() || n.RetryPaused() {
		t.Error("a user disconnect must clear the pause and unlist")
	}
	// Connecting again clears a pause too.
	n.retryPaused = true
	n.Disconnect()
	if n.RetryPaused() {
		t.Error("Disconnect must clear the pause")
	}
}
