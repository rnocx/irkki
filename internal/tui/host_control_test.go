package tui

import (
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/rnocx/irkki/internal/core"
)

// A server that takes connections and says nothing.
func silentServer(t *testing.T) (string, *atomic.Int32) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	dials := &atomic.Int32{}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			dials.Add(1)
			t.Cleanup(func() { c.Close() })
		}
	}()
	return l.Addr().String(), dials
}

func TestHostControlNeverAsks(t *testing.T) {
	a, vault := vaultApp(t)
	address, dials := silentServer(t)
	other := &network{profile: core.Profile{ID: "other", Name: "Other"}, state: core.NewState("me"), status: "connected"}
	a.networks = []*network{other}
	a.selected = selection{other, "Server"}
	plain := core.Profile{ID: "plain", Name: "Plain", Nick: "me", Address: address, DisableTLS: true}
	saved := plain
	saved.ID, saved.Name, saved.SASLUser, saved.RememberPassword = "saved", "Saved", "me", true
	typed := plain
	typed.ID, typed.Name, typed.SASLUser = "typed", "Typed", "me"
	remote := plain
	remote.ID, remote.Backend = "remote", "irkki"
	child := plain
	child.ID, child.ParentID = "child", "plain"
	a.profiles = []core.Profile{plain, saved, typed, remote, child}
	runSim(t, a)

	result := make(chan string, 4)
	ask := func(f func(done func(string))) string {
		a.ui.QueueUpdateDraw(func() { f(func(code string) { result <- code }) })
		code := <-result
		a.ui.QueueUpdate(func() {
			if a.frontForm() != nil || a.selected != (selection{other, "Server"}) {
				t.Error("asked or moved", code, a.selected.name)
			}
		})
		return code
	}
	connect := func(id string) string { return ask(func(done func(string)) { a.hostConnect(id, false, still, done) }) }
	reconnect := func(id string) string { return ask(func(done func(string)) { a.hostConnect(id, true, still, done) }) }
	disconnect := func(id string) string { return ask(func(done func(string)) { a.hostDisconnect(id, still, done) }) }
	want := func(what, got, code string) {
		t.Helper()
		if got != code {
			t.Errorf("%s: %q, want %q", what, got, code)
		}
	}
	for _, id := range []string{"remote", "child", "missing", ""} {
		want(id, connect(id), hostUnknown)
	}
	want("never connected", disconnect("plain"), hostAlready)
	want("locked", connect("saved"), hostLocked)
	if err := vault.Create("master password"); err != nil {
		t.Fatal(err)
	}
	want("not stored", connect("saved"), hostNoPassword)
	want("never saved", connect("typed"), hostNoPassword)
	want("connect", connect("plain"), "")
	want("twice", connect("plain"), hostAlready)
	waitSim(t, a, func() bool { return dials.Load() == 1 })

	// A password typed here would be gone after a disconnect.
	var live *network
	a.ui.QueueUpdateDraw(func() {
		a.connectNetwork(typed, "typed password", "", false)
		live, _, _ = a.hostTarget("typed")
	})
	want("would lock out", disconnect("typed"), hostNoPassword)
	a.ui.QueueUpdate(func() {
		if live.status != "connecting" {
			t.Error("disconnected anyway", live.status)
		}
	})
	want("reconnect keeps it", reconnect("typed"), "")

	want("stored", func() string {
		if err := vault.Set(core.CredentialKey(saved, false), "stored password"); err != nil {
			t.Fatal(err)
		}
		return connect("saved")
	}(), "")
	want("disconnect", disconnect("saved"), "")
	want("disconnect twice", disconnect("saved"), hostAlready)

	a.ui.QueueUpdateDraw(func() {
		n, _, _ := a.hostTarget("saved")
		n.status, n.usedCode = "connected", true
	})
	want("code on disconnect", disconnect("saved"), hostNeedsCode)
	want("code on reconnect", reconnect("saved"), hostNeedsCode)

	// The store holds a different password from the one that signed in.
	a.ui.QueueUpdateDraw(func() { a.connectNetwork(saved, "typed over it", "", false) })
	want("stale stored password", disconnect("saved"), hostNoPassword)

	// A one-time code from an earlier session does not stick.
	a.ui.QueueUpdateDraw(func() {
		n, _, _ := a.hostTarget("saved")
		n.status, n.usedCode, n.secret = "disconnected", true, "" // so the store is read
	})
	want("after a code", connect("saved"), "")
	want("disconnect after it", disconnect("saved"), "")

	a.ui.QueueUpdateDraw(func() {
		a.networks = append(a.networks, &network{profile: core.Profile{ID: "plain/1", ParentID: "plain"}, state: core.NewState("me")})
	})
	want("bouncer with networks", disconnect("plain"), hostHasChild)

	// The profile is edited while the store is being read.
	edited := make(chan string, 1)
	a.ui.QueueUpdateDraw(func() {
		n, _, _ := a.hostTarget("saved")
		n.status, n.secret = "disconnected", ""
		a.hostConnect("saved", false, still, func(code string) { edited <- code })
		for i := range a.profiles {
			if a.profiles[i].ID == "saved" {
				a.profiles[i].Address = "127.0.0.1:1"
			}
		}
	})
	want("edited", <-edited, hostChanged)
	a.ui.QueueUpdate(func() {
		for i := range a.profiles {
			if a.profiles[i].ID == "saved" {
				a.profiles[i].Address = address
			}
		}
	})

	// A guest's reconnect keeps what was joined and closed since the last save.
	a.ui.QueueUpdateDraw(func() {
		n, _, _ := a.hostTarget("saved")
		n.status, n.secret = "connected", "stored password"
		n.profile.Channels = []string{"#joined"}
		n.closed["bob"] = true
	})
	want("reconnect", reconnect("saved"), "")
	a.ui.QueueUpdate(func() {
		n, _, _ := a.hostTarget("saved")
		if !slices.Contains(n.profile.Channels, "#joined") || !n.closed["bob"] {
			t.Error("forgot", n.profile.Channels, n.closed)
		}
	})

	// An edited bouncer account would take its networks with it.
	a.ui.QueueUpdateDraw(func() {
		n, _, _ := a.hostTarget("plain")
		n.profile.Address = "127.0.0.1:2"
	})
	want("edited bouncer", reconnect("plain"), hostHasChild)

	// A live SSH secret that can't be found again keeps the link up.
	a.ui.QueueUpdateDraw(func() {
		n, _, _ := a.hostTarget("saved")
		n.status, n.profile.SSHSecret, n.profile.SSHHost = "connected", "typed", "elsewhere"
	})
	want("ssh secret", reconnect("saved"), hostNoPassword)
	a.ui.QueueUpdateDraw(func() {
		n, _, _ := a.hostTarget("saved")
		n.status, n.profile.SSHSecret, n.profile.SSHHost = "disconnected", "", ""
	})

	// The request is withdrawn while the store is being read.
	withdrawn := make(chan string, 1)
	gone := false
	a.ui.QueueUpdateDraw(func() {
		n, _, _ := a.hostTarget("saved")
		n.status, n.secret = "disconnected", ""
		a.hostConnect("saved", false, func() bool { return !gone }, func(code string) { withdrawn <- code })
		gone = true
	})
	want("withdrawn", <-withdrawn, hostChanged)
	a.ui.QueueUpdate(func() {
		if n, _, _ := a.hostTarget("saved"); n.status != "disconnected" {
			t.Error("connected anyway", n.status)
		}
	})

	// Someone here connects while the store is being read.
	codes := make(chan string, 2)
	a.ui.QueueUpdateDraw(func() {
		n, _, _ := a.hostTarget("saved")
		n.status, n.secret = "disconnected", ""
		a.hostConnect("saved", false, still, func(code string) { codes <- code })
		n.status, n.usedCode, n.secret = "disconnected", false, ""
		a.hostConnect("saved", false, still, func(code string) { codes <- code })
		a.connectNetwork(saved, "typed here", "", false)
	})
	want("second at once", <-codes, hostBusyCode)
	want("overtaken", <-codes, hostChanged)
}

func TestHostConnectLeavesTheCodeDialogClosed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"totp":true,"password_hash_algo":"plain"}`))
	}))
	defer server.Close()
	a, _ := vaultApp(t)
	a.profiles = []core.Profile{{ID: "wee", Name: "Wee", Backend: "weechat", Address: strings.Replace(server.URL, "http://", "ws://", 1), DisableTLS: true, Password: "canary"}}
	runSim(t, a)
	result := make(chan string, 1)
	a.ui.QueueUpdateDraw(func() { a.hostConnect("wee", false, still, func(code string) { result <- code }) })
	if code := <-result; code != "" {
		t.Fatal(code)
	}
	waitSim(t, a, func() bool {
		n, _, _ := a.hostTarget("wee")
		return n.status == "needs TOTP"
	})
	a.ui.QueueUpdate(func() {
		if a.frontForm() != nil {
			t.Error("opened a dialog")
		}
	})
}

func still() bool { return true }
