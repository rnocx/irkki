//go:build cgo && !ci && !noweb

package gioui

import (
	"net"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
	"github.com/rnocx/irkki/internal/remote"
	"github.com/rnocx/irkki/internal/session"
	"github.com/rnocx/irkki/internal/webbridge"
)

// ownNetwork adds a network of this computer that isn't connected, so it has no
// row in the sidebar.
func ownNetwork(a *App, id string) *network {
	return a.netOf(a.mgr.Add(core.Profile{ID: id, Name: id, Address: "127.0.0.1:1", Nick: "me"}))
}

// silentServer accepts connections and never says anything.
func silentServer(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		var held []net.Conn
		for {
			c, err := l.Accept()
			if err != nil {
				for _, c := range held {
					c.Close()
				}
				return
			}
			held = append(held, c)
		}
	}()
	return l.Addr().String()
}

// liveNetwork is a network of this computer with a row in the sidebar.
func liveNetwork(t *testing.T, a *App, id string) *network {
	t.Helper()
	n := a.netOf(a.mgr.Connect(core.Profile{ID: id, Name: id, Address: silentServer(t), Nick: "me", DisableTLS: true}, "", ""))
	if !n.Listed() {
		t.Fatal("not listed")
	}
	return n
}

// A view that goes away under the user holds the next Enter, whatever is on the
// other side and even with nothing typed.
func TestForcedMovesHold(t *testing.T) {
	a, _, _ := relayApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	n := ownNetwork(a, "own")
	for name, dest := range map[string]selection{"network": {n, "Server"}, "mentions": {}, "window": {nil, consoleView}} {
		a.selectBuffer(ownNetwork(a, "other"), "Server")
		a.input.SetText("")
		a.forceView(dest.net, dest.name)
		enter(a, "/netstatus")
		if a.input.Text() != "/netstatus" {
			t.Error("ran at once:", name)
		}
	}
}

// A relay that drops for good leaves its buffers, with or without anywhere
// listed to go.
func TestRelayGoneForGoodHolds(t *testing.T) {
	for name, local := range map[string]bool{"to a local network": true, "to nothing": false} {
		t.Run(name, func(t *testing.T) {
			a, _, root, _ := hostWindowApp(t)
			a.mgr.Lock()
			defer a.mgr.Unlock()
			var own *network
			if local {
				own = liveNetwork(t, a, "own")
			}
			a.selectBuffer(root, session.HostWindow)
			a.input.SetText("")
			root.UserDisconnect()
			a.keepSelectionListed()
			if a.sel.net != own {
				t.Fatal("landed on", a.sel.name)
			}
			enter(a, "/server remove own")
			if a.input.Text() != "/server remove own" || a.dlg != nil {
				t.Error("ran on this computer")
			}
		})
	}
}

func TestAskingForAHostWindow(t *testing.T) {
	a, _, root, _ := mergedApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.switchTarget() // back to this computer
	a.selectBuffer(nil, "")
	a.submit("/go Irkki @ " + root.Label())
	if a.target() != root || a.typing.held {
		t.Error("not typing to the host", a.typing.held)
	}
	// Reaching it any other way doesn't say where, so it is asked first.
	a.typing = typingTarget{}
	a.selectBuffer(nil, "")
	a.selectBuffer(root, session.HostWindow)
	enter(a, "/remote list")
	if a.input.Text() != "/remote list" || strings.Contains(consoleText(a), "Remotes ·") {
		t.Error("ran", consoleText(a))
	}
}

// Something finishing late must not swap the line under Enter, and a line
// already waiting where the view goes is held.
func TestLateMoves(t *testing.T) {
	a, _, _ := relayApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	from, to := ownNetwork(a, "from"), ownNetwork(a, "to")
	from.Open("#here")
	a.selectBuffer(to, "Server")
	a.input.SetText("/quit")
	a.selectBuffer(from, "Server")

	a.input.SetText("/msg NickServ identify hun")
	from.JoinFocus = "#pub"
	from.Open("#pub")
	a.mgr.OnOwnJoin(from.Network, "#pub")
	if a.sel.name != "Server" {
		t.Error("a join moved a half-typed line to", a.sel.name)
	}
	if a.offerView(to, "Server") {
		t.Error("moved from under a typed line")
	}

	a.input.SetText("")
	if !a.offerView(to, "Server") {
		t.Fatal("did not move")
	}
	if !a.holdRebound() {
		t.Error("the old line would run")
	}

	// A click still goes there when nothing has changed since it.
	a.selectBuffer(from, "#here")
	a.input.SetText("draft")
	a.showAsked(to, "Server", a.clickState())
	if a.sel.net != to || !a.holdRebound() {
		t.Error("the click did nothing, or its line was not held", a.sel.name)
	}
}

func TestEnterAfterAViewChange(t *testing.T) {
	a, _, _ := relayApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	from, to := ownNetwork(a, "from"), ownNetwork(a, "to")
	a.selectBuffer(to, "Server")
	a.input.SetText("/netstatus")
	a.selectBuffer(from, "Server")
	a.frameSel, a.drawn = a.sel, true
	a.selectBuffer(to, "Server") // before the next frame
	a.enterPressed()
	if a.input.Text() != "/netstatus" {
		t.Fatal("ran")
	}
	// The key still held down doesn't get past the hold.
	a.frameSel = a.sel
	a.enterPressed()
	if a.input.Text() != "/netstatus" {
		t.Fatal("a repeat ran it")
	}
	// A separate press, some time later.
	a.quietUntil, a.swallowed = time.Time{}, time.Time{}
	a.enterPressed()
	if a.input.Text() != "" {
		t.Error("never runs", a.input.Text())
	}
}

func TestSwappedHostNetworkHolds(t *testing.T) {
	a, h, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	// The relay keeps its own row, with its Server buffer, while the window is hidden.
	a.mgr.Lock()
	a.hideRows.irkki = true
	a.mgr.Unlock()
	a.mgr.Lock()
	root := a.netOf(alpha.Parent)
	a.selectBuffer(root, "Server")
	a.input.SetText("/nick other")
	a.noteTyped()
	root.view("Server").rebound = true
	// Leaving and coming back keeps what the line was typed for.
	a.selectBuffer(alpha, "#go")
	a.selectBuffer(root, "Server")
	a.mgr.Unlock()
	h.Publish([]webbridge.Network{{ID: 9, Name: "beta", Buffers: []webbridge.Buffer{{ID: 20, Target: 21, Name: "#x", OwnNick: "me"}}}})
	until(t, a, "the swap", func() bool {
		return a.soleHostNetwork() != "" && root.view("Server").typedFor != a.soleHostNetwork()
	})
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.submitInput()
	if a.input.Text() != "/nick other" || a.sel.net != root {
		t.Error("went to another network", a.sel.name)
	}
	// One hold in all, even on a buffer that was already holding.
	a.quietUntil = time.Time{}
	a.submitInput()
	if a.input.Text() != "" {
		t.Error("held twice")
	}
}

// A password line typed for a host goes nowhere once its window closes.
func TestWithdrawnWindowDropsPasswords(t *testing.T) {
	for _, line := range []string{"/SERVER add x h -password=hunter2", "/irkki server add x h -password=hunter2", " /relay password hunter2"} {
		t.Run(line, func(t *testing.T) {
			a, _, root, _ := hostWindowApp(t)
			a.mgr.Lock()
			defer a.mgr.Unlock()
			a.selectBuffer(root, session.HostWindow)
			a.input.SetText(line)
			a.mgr.OnRelayClosing(root.Network, session.HostWindow)
			v := root.view("Server")
			if strings.Contains(a.input.Text()+v.draft+strings.Join(v.history, " "), "hunter2") {
				t.Error("kept", a.input.Text(), v.history)
			}
		})
	}
}

func TestPasswordLinesAreNotKeptAside(t *testing.T) {
	a, _, _ := relayApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	n := ownNetwork(a, "own")
	a.selectBuffer(n, "Server")
	n.view("Server").history = []string{"/netstatus"}
	const line = "/remote add home https://x hunter2"
	a.input.SetText(line)
	// Choosing the buffer already on screen leaves the line there.
	a.selectBuffer(n, "Server")
	if a.input.Text() != line {
		t.Fatal("wiped", a.input.Text())
	}
	a.historyStep(-1)
	a.selectBuffer(nil, "")
	a.selectBuffer(n, "Server")
	a.historyStep(1)
	if strings.Contains(a.input.Text(), "hunter2") {
		t.Error("Down brought it back")
	}
}

func TestNickMenuAfterTheViewMoved(t *testing.T) {
	a, _, _ := relayApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	one, two := ownNetwork(a, "one"), ownNetwork(a, "two")
	a.selectBuffer(one, "Server")
	a.openNickMenu(one, "bob")
	items := a.menu.items
	a.selectBuffer(two, "Server")
	i := slices.IndexFunc(items, func(m menuItem) bool { return m.label == "Mention" })
	items[i].run()
	if a.input.Text() != "" {
		t.Error("acted on another buffer", a.input.Text())
	}
}

// What the user closes or disconnects themselves costs no extra Enter.
func TestOwnActionsNeedNoSecondEnter(t *testing.T) {
	a, _, _ := relayApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	n := ownNetwork(a, "own")
	a.openWindow("s", "w")
	a.selectBuffer(nil, windowPrefix+windowKey("s", "w"))
	a.input.SetText("")
	a.dropWindow(windowKey("s", "w"), true)
	if a.holdRebound() {
		t.Error("held after closing a window")
	}
	a.selectBuffer(n, "Server")
	a.input.SetText("")
	a.disconnect(n)
	a.keepSelectionListed()
	if a.holdRebound() {
		t.Error("held after disconnecting")
	}
}

// A hold with nothing waiting ends when the user goes elsewhere.
func TestHoldEndsOnLeaving(t *testing.T) {
	a, _, _ := relayApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	one, two := ownNetwork(a, "one"), ownNetwork(a, "two")
	a.selectBuffer(two, "Server")
	a.forceView(one, "Server")
	a.selectBuffer(two, "Server")
	a.selectBuffer(one, "Server")
	if a.holdRebound() {
		t.Error("still held")
	}
}

// Leaving Help after its network has gone must not put a line under Enter.
func TestHelpAfterItsNetworkWent(t *testing.T) {
	a, _, _ := relayApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	one, two := liveNetwork(t, a, "one"), liveNetwork(t, a, "two")
	a.selectBuffer(one, "Server")
	a.input.SetText("/netstatus")
	a.selectBuffer(two, "Server")
	a.submit("/help")
	a.mgr.Remove(two.Network)
	a.closeHelp()
	if a.sel.net != one {
		t.Fatal("landed on", a.sel.name)
	}
	enter(a, a.input.Text())
	if a.input.Text() != "/netstatus" {
		t.Error("ran")
	}
}

// Another network being disconnected doesn't stand for the one on screen.
func TestOnlyTheDisconnectedViewGoesUnheld(t *testing.T) {
	a, _, _ := relayApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	one, two := liveNetwork(t, a, "one"), liveNetwork(t, a, "two")
	liveNetwork(t, a, "three")
	a.selectBuffer(two, "Server")
	a.disconnect(one)
	two.UserDisconnect() // stands for a loss
	a.keepSelectionListed()
	if !a.holdRebound() {
		t.Error("not held")
	}
}

// A chat the user parted goes without a hold. It is held once they have come
// back to it, or when they were still typing.
func TestPartNeedsNoSecondEnter(t *testing.T) {
	for name, tc := range map[string]struct {
		back, typing, held bool
	}{"parted": {}, "came back": {back: true, held: true}, "typing": {typing: true, held: true}} {
		t.Run(name, func(t *testing.T) {
			a, _, s := relayApp(t)
			alpha := openChannel(t, a, s.URL)
			a.mgr.Lock()
			defer a.mgr.Unlock()
			a.noteLeaving(alpha, "#go")
			if tc.back {
				a.selectBuffer(alpha, "Server")
				a.selectBuffer(alpha, "#go")
			}
			if tc.typing {
				a.input.SetText("/clo")
			}
			a.mgr.OnRelayClosing(alpha.Network, "#go")
			if held := a.holdRebound(); held != tc.held {
				t.Error("held", held)
			}
		})
	}
}

// A script's move is refused under an overlay, and typing straight after one is
// held.
func TestScriptMoves(t *testing.T) {
	a, _, _ := relayApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	from, to := ownNetwork(a, "from"), ownNetwork(a, "to")
	a.selectBuffer(from, "Server")
	a.openSwitcher()
	a.offerUnasked(to, "Server")
	if a.sel.net != from {
		t.Error("moved under the switcher")
	}
	a.switcher.open = false
	a.offerUnasked(to, "Server")
	a.input.SetText("h")
	a.typedAfterMove()
	if !a.holdRebound() {
		t.Error("not held")
	}
}

// Pressing Enter again gets through in the end.
func TestSwallowingEnds(t *testing.T) {
	a, _, _ := relayApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.selectBuffer(ownNetwork(a, "own"), "Server")
	a.input.SetText("/netstatus")
	a.quiet()
	a.enterPressed()
	if a.input.Text() == "" {
		t.Fatal("ran")
	}
	// Repeats of a held key stay swallowed past the limit.
	a.quietEnd = time.Now()
	a.enterPressed()
	if a.input.Text() == "" {
		t.Fatal("a held key got through")
	}
	a.swallowed = time.Time{}
	a.enterPressed()
	if a.input.Text() != "" {
		t.Error("never ran")
	}
}

// A server waiting for its password at startup is shown once it connects.
func TestStartupWithASavedPassword(t *testing.T) {
	a, _ := clockApp(t, core.Profile{ID: "p1", Name: "Auto", Address: silentServer(t), Nick: "me", DisableTLS: true, SASLUser: "me", RememberPassword: true, ConnectOnStart: true})
	v := credentials.NewVault(filepath.Join(t.TempDir(), "credentials.enc"))
	v.SetKDF(credentials.KDF{Time: 1, Memory: 8, Threads: 1})
	if err := v.Create("a long master password"); err != nil {
		t.Fatal(err)
	}
	profiles, err := core.LoadProfiles()
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Set(core.CredentialKey(profiles[0], false), "pw"); err != nil {
		t.Fatal(err)
	}
	v.Lock()
	t.Cleanup(a.mgr.Shutdown)
	a.mgr.Lock()
	a.store, a.vault = v, v
	a.startupConnections()
	a.keepSelectionListed() // the first frame
	a.mgr.Unlock()
	answer(t, a, "a long master password")
	until(t, a, "the server on screen", func() bool { return a.sel.net != nil && a.sel.net.ID == "p1" })
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if a.holdRebound() {
		t.Error("held at startup")
	}
}

// Connecting a relay shows it, also from a view that a loss left held.
func TestConnectClickShowsFromAHeldView(t *testing.T) {
	a, _, s := relayApp(t)
	// The relay keeps its own row, with its Server buffer, while the window is hidden.
	a.mgr.Lock()
	a.hideRows.irkki = true
	a.mgr.Unlock()
	a.mgr.Lock()
	a.forceView(nil, "")
	a.mgr.Unlock()
	if err := remote.Save(a.store, "home", remote.Login{URL: s.URL, Password: relayTestPassword, AllowPlain: true}); err != nil {
		t.Fatal(err)
	}
	a.mgr.Lock()
	a.openRemote("home", true)
	a.mgr.Unlock()
	until(t, a, "the relay on screen", func() bool { return a.sel.net != nil && a.sel.net == a.remoteNetwork("home") })
}
