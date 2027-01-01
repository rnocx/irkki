//go:build cgo && !ci && !noweb

package gioui

import (
	"slices"
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/session"
	"github.com/rnocx/irkki/internal/webbridge"
)

// rowNames are the sidebar's network and buffer rows, as drawn.
func rowNames(a *App) []string {
	var out []string
	for _, r := range a.sidebarRows() {
		switch {
		case r.net == nil:
		case r.header:
			out = append(out, a.netLabel(r.net))
		case r.loose:
			out = append(out, "Irkki @ "+r.net.Label())
		default:
			out = append(out, "  "+r.name)
		}
	}
	return out
}

func TestRelayNetworksAreListedFlat(t *testing.T) {
	a, _, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	root := a.netOf(alpha.Parent)
	for _, tabs := range []bool{false, true} {
		a.sidebarTabs = tabs
		root.collapsed = true
		a.selectBuffer(alpha, "#go")
		if got := rowNames(a); !slices.Equal(got, []string{"alpha", "  #go"}) {
			t.Error("tabs", tabs, got)
		}
	}
	for _, r := range a.allBuffers() {
		if r.net == root {
			t.Error("the remote's Server is still numbered or stepped to", r.name)
		}
	}
	// Asking for it shows the window instead.
	a.selectBuffer(root, "Server")
	if !a.onConsole() {
		t.Error("opened", a.sel.name)
	}
	// What the remote says there is shown in the window, and kept in case the
	// window is hidden.
	root.Notice("Server", "something about the link")
	a.mirrorRemotes()
	a.mirrorRemotes()
	if n := strings.Count(consoleText(a), "[home] something about the link"); n != 1 {
		t.Error("shown", n, "times")
	}
	if a.totalUnread() != 0 {
		t.Error("unread", a.totalUnread())
	}
	a.hideRows.irkki = true
	root.collapsed = false
	a.sidebarTabs = false
	if got := rowNames(a); !slices.Equal(got, []string{"home", "home / alpha", "  #go"}) {
		t.Error("hidden window", got)
	}
}

// Showing the window again takes the remote's Server buffer off the screen, and
// a line typed there must not run here on the next Enter.
func TestShowingTheWindowOverARemoteServer(t *testing.T) {
	a, _, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	root := a.netOf(alpha.Parent)
	a.hideRows.irkki = true
	a.selectBuffer(root, "Server")
	a.input.SetText("/quit")
	a.hideRows.irkki = false
	a.syncMerged()
	if !a.onConsole() || !a.typing.held {
		t.Fatal("not held on", a.sel.name)
	}
	if root.view("Server").draft != "/quit" {
		t.Error("the line was lost")
	}
}

// A chat the host drops sends the user to the window. Its own line is held
// while it stands in for the chat, and no longer once the chat is back.
func TestFlatDroppedChatAndReturn(t *testing.T) {
	a, h, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	a.mgr.Lock()
	a.console.view.draft = "/remote list"
	a.selectBuffer(alpha, "#go")
	a.input.SetText("half a message")
	a.mgr.Unlock()
	h.Publish([]webbridge.Network{{ID: 9, Name: "beta", Buffers: []webbridge.Buffer{{ID: 20, Target: 21, Name: "#x", OwnNick: "me"}}}})
	until(t, a, "the drop", func() bool { return a.onConsole() })
	a.mgr.Lock()
	if a.input.Text() != "/remote list" || !a.typing.held {
		t.Fatal("the window's line would run", a.input.Text())
	}
	a.mgr.Unlock()
	h.Publish([]webbridge.Network{{ID: 1, Name: "alpha", Buffers: []webbridge.Buffer{{ID: 2, Target: 4, Name: "#go", OwnNick: "me"}}}})
	until(t, a, "the return", func() bool { return a.sel.net != nil && a.sel.name == "#go" })
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if a.input.Text() != "half a message" || a.typing.held {
		t.Error("back with", a.input.Text(), a.typing.held)
	}
}

// Connecting a relay doesn't take the user out of a chat.
func TestConnectingARelayLeavesAChat(t *testing.T) {
	a, _, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.selectBuffer(alpha, "#go")
	if a.offerView(a.netOf(alpha.Parent), "Server") || a.sel.net != alpha {
		t.Error("moved to", a.sel.name)
	}
}

// A draft with two chats to go to is parked in the window, never over a line
// that is there or on the way to a host.
func TestFlatParkedDraft(t *testing.T) {
	a, _, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	root := a.netOf(alpha.Parent)
	a.selectBuffer(nil, consoleView)
	draft := keptDraft{key: chatKey{"home", "home / alpha", "#go"}, text: "a message"}
	a.input.SetText("/remote list")
	if a.parkDraft(root, draft, false) || a.input.Text() != "/remote list" {
		t.Error("took the place of", a.input.Text())
	}
	a.input.SetText("")
	if !a.parkDraft(root, draft, false) || a.input.Text() != "a message" {
		t.Error("not parked", a.input.Text())
	}
	a.submitInput()
	if a.input.Text() != "a message" {
		t.Error("sent from the window")
	}
}

// Closing something in a host window or network leaves the window's waiting
// line held.
func TestFlatCloseHoldsTheWindowLine(t *testing.T) {
	for _, window := range []bool{true, false} {
		a, _, root, _ := mergedApp(t)
		a.mgr.Lock()
		a.mergeIrkki = false
		a.syncMerged()
		if window {
			a.selectBuffer(root, session.HostWindow)
		} else {
			a.selectBuffer(a.netOf(a.mgr.Children(root.Network)[0]), "Server")
		}
		a.console.view.draft = "/remote remove home"
		a.input.SetText("/close")
		a.submitInput()
		if !a.onConsole() || a.input.Text() != "/remote remove home" || !a.typing.held {
			t.Error("window", window, "would run", a.sel.name, a.input.Text(), a.typing.held)
		}
		a.mgr.Unlock()
	}
}

// Retrying a dead link says so once.
func TestFlatOutageIsSaidOnce(t *testing.T) {
	a, _, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	root := a.netOf(alpha.Parent)
	a.mirrorRemotes()
	for _, wait := range []string{"1s", "2s", "4s"} {
		root.Notice("Server", "Connecting to home…")
		root.Notice("Server", "Connection lost: refused")
		root.Notice("Server", "Reconnecting in "+wait+"…")
	}
	a.mirrorRemotes()
	for _, line := range []string{"Connection lost: refused", "Reconnecting in"} {
		if n := strings.Count(consoleText(a), line); n != 1 {
			t.Error(line, n)
		}
	}
	// An answer asked for with nothing selected appears once.
	a.selectBuffer(nil, "")
	a.report("Remotes")
	a.mirrorRemotes()
	if n := strings.Count(consoleText(a), "Remotes"); n != 1 {
		t.Error("answer shown", n)
	}
}

// With the host's window merged into this one, it is no reason to drop the
// relay's row.
func TestFlatMergedWindowKeepsARow(t *testing.T) {
	a, h, root, _ := mergedApp(t)
	h.Publish([]webbridge.Network{{ID: 90, Name: "Irkki", Buffers: []webbridge.Buffer{{ID: 91, Status: true, Host: true, Name: "Irkki"}}}})
	until(t, a, "the networks to go", func() bool {
		for _, n := range a.mgr.Children(root.Network) {
			if n.Listed() {
				return false
			}
		}
		return root.HasBuffer(session.HostWindow)
	})
	a.mgr.Lock()
	defer a.mgr.Unlock()
	row := func() bool {
		return slices.ContainsFunc(a.sidebarRows(), func(r sbRow) bool { return r.net == root })
	}
	a.mergeIrkki = true
	a.syncMerged()
	if !row() {
		t.Error("no row at all", rowNames(a))
	}
}

// A hold set for another reason is not one a returning draft may lift.
func TestFlatHostHoldIsNotLifted(t *testing.T) {
	a, _, root, _ := mergedApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.mergeIrkki = true
	a.syncMerged()
	a.selectBuffer(nil, consoleView)
	a.typing.n = nil
	a.typing.held, a.typing.byMove = true, true
	a.selectBuffer(root, session.HostWindow)
	if !a.typing.held || a.typing.byMove {
		t.Error("held", a.typing.held, "by move", a.typing.byMove)
	}
}

// The advice given for a hidden host network works.
func TestFlatHiddenNetworkComesBack(t *testing.T) {
	a, _, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	a.mgr.Lock()
	root := a.netOf(alpha.Parent)
	alpha.CloseBuffer("Server")
	a.mirrorRemotes()
	if alpha.Listed() || !strings.Contains(consoleText(a), "/remote reconnect home brings it back") {
		t.Fatal(alpha.Listed(), consoleText(a))
	}
	a.selectBuffer(nil, consoleView)
	a.submit("/remote reconnect home")
	a.mgr.Unlock()
	until(t, a, "the network", func() bool {
		for _, n := range a.mgr.Children(root.Network) {
			if n.Listed() {
				return true
			}
		}
		return false
	})
}

// A retry someone asks for, a changed port, and a drop after the window was
// hidden are each reported.
func TestFlatOutageIsSaidAgain(t *testing.T) {
	a, _, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	root := a.netOf(alpha.Parent)
	for _, port := range []string{"51234", "51999"} {
		if got := a.repeatsOutage("x", "Connection lost: read udp 10.0.0.1:"+port+"->10.0.0.2:53: timeout"); got != (port == "51999") {
			t.Error(port, got)
		}
	}
	a.repeatsOutage(root.ID, "Connection lost: refused")
	a.openRemote("home", false)
	if a.repeatsOutage(root.ID, "Connection lost: refused") {
		t.Error("the asked retry was silent")
	}
}

func TestFlatOutageAfterHiddenWindow(t *testing.T) {
	a, _, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	root := a.netOf(alpha.Parent)
	a.repeatsOutage(root.ID, "Connection lost: refused")
	a.hideRows.irkki = true
	a.mirrorRemotes()
	a.hideRows.irkki = false
	if a.repeatsOutage(root.ID, "Connection lost: refused") {
		t.Error("still counted after the link came back")
	}
}

// An answer still reaches the chat it was asked in after the user has moved.
func TestFlatAnswerReachesItsChat(t *testing.T) {
	a, _, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	asked := selection{alpha, "#go"}
	a.selectBuffer(nil, "")
	a.answerAt(asked, []string{"the answer"})
	if !strings.Contains(strings.Join(alpha.State.Buffer("#go").Lines, "\n"), "the answer") {
		t.Error("dropped", alpha.State.Buffer("#go").Lines)
	}
}

// Network status opens for the relay that was clicked.
func TestFlatNetworkStatusOfARelay(t *testing.T) {
	a, _, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	root := a.netOf(alpha.Parent)
	a.showStatus(root)
	if !a.netstat.open || a.netstatNet() != root || a.netstat.page != 0 {
		t.Error("shows", a.netstat.open, a.netstat.page)
	}
}

// A relay added again under the same name is mirrored from the start.
func TestFlatForgetMirror(t *testing.T) {
	a, _, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	root := a.netOf(alpha.Parent)
	a.mirrorRemotes()
	id := root.ID
	a.mgr.Remove(root.Network)
	if _, ok := a.console.mirrored[id]; ok {
		t.Error("still remembered")
	}
}
