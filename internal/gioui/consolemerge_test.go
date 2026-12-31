//go:build cgo && !ci && !noweb

package gioui

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/command"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relayapi"
	"github.com/rnocx/irkki/internal/remote"
	"github.com/rnocx/irkki/internal/webbridge"
)

// mergedApp is an app looking at the merged window, typing to the host.
func mergedApp(t *testing.T) (*App, relayTestHost, *network, func()) {
	t.Helper()
	a, h, root, stop := hostWindowApp(t)
	a.mgr.Lock()
	a.mergeIrkki, a.mgr.Focused = true, true
	a.selectBuffer(nil, "")
	a.selectBuffer(nil, consoleView)
	a.switchTarget()
	a.mgr.Unlock()
	if a.typing.n != root {
		t.Fatal("not typing to the host")
	}
	return a, h, root, stop
}

// enter is what the Enter key does with the line in the input.
func enter(a *App, line string) {
	a.input.SetText(line)
	a.submitInput()
}

func TestMergedWindowRoutesToTheHost(t *testing.T) {
	a, h, root, _ := mergedApp(t)
	a.mgr.Lock()
	for _, name := range a.allBuffers() {
		if name.net.IsHostWindow(name.name) {
			t.Error("the host's window still has a row")
		}
	}
	a.selectBuffer(root, "Irkki")
	if !a.onConsole() {
		t.Error("the host's window opened apart", a.sel.name)
	}
	before, err := os.ReadFile(configPath(t))
	if err != nil {
		t.Fatal(err)
	}
	nets := len(a.mgr.Nets)
	for _, line := range []string{"/relay stop", "/web start", "/vault lock", "/disconnect", "/connect", "/remote remove home", "hello", "//hello", "/quit", "/settings"} {
		enter(a, line)
		if a.input.Text() != line || a.settings.open || a.dlg != nil || a.prompt != nil {
			t.Error("acted on", line)
		}
	}
	// Menus and shortcuts don't pass the input.
	a.runCommand(command.Parse("/disconnect"))
	a.runCommand(command.Parse("/settings"))
	if len(a.mgr.Nets) != nets || a.settings.open {
		t.Error("a menu acted on this computer")
	}
	a.input.SetText("")
	enter(a, "/connect One")
	a.mgr.Unlock()
	select {
	case got := <-h.changes:
		if got != "connect p-one" {
			t.Fatal(got)
		}
	case <-time.After(3 * time.Second):
		a.mgr.Lock()
		defer a.mgr.Unlock()
		t.Fatal("not asked", a.typing, a.sel.name, root.State.Buffer("Irkki").Lines, consoleText(a))
	}
	until(t, a, "the answer", func() bool { return len(a.hostBusy) == 0 })
	a.mgr.Lock()
	defer a.mgr.Unlock()
	// The host's lines are shown with this computer's and never copied there.
	shown := a.bufferText()
	if !strings.Contains(shown, "[home] > /connect One") || strings.Contains(consoleText(a), "> /connect One") {
		t.Error("merged lines", shown)
	}
	// Up offers a host's lines only while typing to it.
	a.input.SetText("")
	a.historyStep(-1)
	if a.input.Text() != "/connect One" {
		t.Error("host history", a.input.Text())
	}
	a.input.SetText("")
	a.switchTarget()
	a.historyStep(-1)
	if a.input.Text() == "/connect One" {
		t.Error("a host's line offered for this computer")
	}
	if after, err := os.ReadFile(configPath(t)); err != nil || string(after) != string(before) {
		t.Error("the configuration changed", err)
	}
}

// Each way of losing the host with a line typed for it. The line must not run
// here on the next Enter.
func TestMergedInputNeverRunsAHostLineHere(t *testing.T) {
	for _, line := range []string{"/remote list", "/server remove one"} {
		lostHostHolds(t, line)
	}
}

func lostHostHolds(t *testing.T, line string) {
	t.Helper()
	ran := "Remotes ·"
	if strings.HasPrefix(line, "/server") {
		ran = "> /server"
	}
	for name, leave := range map[string]func(*testing.T, *App, relayTestHost, func()){
		"link down": func(t *testing.T, a *App, _ relayTestHost, stop func()) {
			a.mgr.Unlock()
			stop()
			until(t, a, "the drop", func() bool { _, _, ok := a.remoteNetwork("home").HostLink(); return !ok })
			a.mgr.Lock()
		},
		"window withdrawn": func(t *testing.T, a *App, h relayTestHost, _ func()) {
			a.mgr.Unlock()
			h.Publish([]webbridge.Network{{ID: 1, Name: "alpha", Buffers: []webbridge.Buffer{{ID: 2, Target: 4, Name: "#go", OwnNick: "me"}}}})
			until(t, a, "the window to go", func() bool { return len(a.mergedHosts()) == 0 })
			a.mgr.Lock()
		},
		"merge off": func(_ *testing.T, a *App, _ relayTestHost, _ func()) { a.mergeIrkki = false; a.syncMerged() },
		"left": func(_ *testing.T, a *App, _ relayTestHost, _ func()) {
			a.selectBuffer(nil, "")
			a.selectBuffer(nil, consoleView)
		},
		"window hidden": func(_ *testing.T, a *App, _ relayTestHost, _ func()) {
			a.hideRows.irkki = true
			a.syncMerged()
			a.hideRows.irkki = false
		},
		"help": func(_ *testing.T, a *App, _ relayTestHost, _ func()) {
			a.input.SetText("")
			enter(a, "/help remote")
			a.useHelp()
			a.input.SetText(line)
		},
	} {
		t.Run(name, func(t *testing.T) {
			a, h, _, stop := mergedApp(t)
			a.mgr.Lock()
			defer a.mgr.Unlock()
			a.input.SetText(line)
			leave(t, a, h, stop)
			if !a.onConsole() || a.input.Text() != line {
				t.Fatal("draft lost", a.sel.name, a.input.Text())
			}
			enter(a, line)
			if a.input.Text() != line || strings.Contains(consoleText(a), ran) {
				t.Fatal("ran here", consoleText(a))
			}
			if !strings.Contains(consoleText(a), "input now goes to this computer") {
				t.Error("not said", consoleText(a))
			}
			enter(a, line)
			if !strings.Contains(consoleText(a), ran) {
				t.Error("a second Enter did not run it", consoleText(a))
			}
		})
	}
}

func TestSwitchTargetOnlyInTheMergedWindow(t *testing.T) {
	a, _, root, _ := hostWindowApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.switchTarget()
	a.selectBuffer(nil, consoleView)
	a.switchTarget()
	if a.typing.n != nil {
		t.Fatal("switched with the windows apart")
	}
	a.mergeIrkki = true
	a.switchTarget()
	if a.target() != root {
		t.Fatal("no host")
	}
	a.switchTarget()
	if a.target() != nil || a.typing.held {
		t.Fatal("not back here")
	}
	if !slices.Contains(a.keys["switch_target"], "Ctrl+T") {
		t.Error("no key", a.keys["switch_target"])
	}
}

// addHost connects a second relay that shares its window.
func addHost(t *testing.T, a *App, name string) *network {
	t.Helper()
	h := relayTestHost{webbridge.NewFeed(), make(chan webbridge.Send, 16), make(chan webbridge.Action, 16), make(chan string, 16)}
	t.Cleanup(h.Close)
	h.Publish([]webbridge.Network{{ID: 1, Name: "beta", Buffers: []webbridge.Buffer{{ID: 2, Target: 4, Name: "#b", OwnNick: "me"}}},
		{ID: 90, Name: "Irkki", Buffers: []webbridge.Buffer{{ID: 91, Status: true, Host: true, Name: "Irkki"}}}})
	s, err := relayapi.Start(relayapi.Config{Address: "127.0.0.1:0", Access: relayapi.Access{Commands: true},
		Verify: func(p string) bool { return p == relayTestPassword }}, h)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Stop)
	if err := remote.Save(a.store, name, remote.Login{URL: s.URL, Password: relayTestPassword, AllowPlain: true}); err != nil {
		t.Fatal(err)
	}
	a.mgr.Lock()
	a.openRemote(name, false) // the host window selected refuses the command
	a.mgr.Unlock()
	var root *network
	until(t, a, "the second window", func() bool {
		root = a.remoteNetwork(name)
		return root != nil && root.HasBuffer("Irkki")
	})
	return root
}

// Two hosts take turns, each with its own history.
func TestMergedTwoHosts(t *testing.T) {
	a, _, home, _ := hostWindowApp(t)
	work := addHost(t, a, "work")
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.mergeIrkki, a.mgr.Focused = true, true
	a.selectBuffer(nil, consoleView)
	a.dlg = &dialogState{}
	a.switchTarget()
	if a.typing.n != nil {
		t.Fatal("switched under a dialog")
	}
	a.dlg = nil
	var seen []string
	for range 3 {
		a.switchTarget()
		name := hereTag
		if n := a.target(); n != nil {
			name = n.Label()
			a.historyView().history = []string{"/from " + name}
		}
		seen = append(seen, name)
	}
	slices.Sort(seen)
	if !slices.Equal(seen, []string{"home", hereTag, "work"}) {
		t.Fatal(seen)
	}
	if home.view("Irkki").history[0] != "/from home" || work.view("Irkki").history[0] != "/from work" {
		t.Error("history shared", home.view("Irkki").history, work.view("Irkki").history)
	}
}

// Losing the host with nothing typed still holds the next line, as does turning
// merging off in a reloaded configuration.
func TestMergedHoldsAfterALossWithNothingTyped(t *testing.T) {
	for name, lose := range map[string]func(*App, *network){
		"config reload": func(a *App, _ *network) { a.applyConfig(core.Config{Desktop: &core.DesktopSettings{}}) },
		"relay removed": func(a *App, root *network) { a.mgr.Remove(root.Network) },
	} {
		t.Run(name, func(t *testing.T) {
			a, _, root, _ := mergedApp(t)
			a.mgr.Lock()
			defer a.mgr.Unlock()
			a.input.SetText("")
			lose(a, root)
			a.target()
			enter(a, "/remote list")
			if a.input.Text() != "/remote list" || strings.Contains(consoleText(a), "Remotes ·") {
				t.Error("ran here", consoleText(a))
			}
		})
	}
}

// After a host is lost the switch key comes back here first, rather than
// moving on to another host.
func TestSwitchAfterALostHost(t *testing.T) {
	a, _, home, _ := hostWindowApp(t)
	addHost(t, a, "work")
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.mergeIrkki, a.mgr.Focused = true, true
	a.selectBuffer(nil, consoleView)
	a.switchTarget()
	for a.target() == home {
		a.switchTarget()
	}
	lost := a.target()
	a.mgr.Remove(lost.Network)
	a.switchTarget()
	if a.target() != nil {
		t.Fatal("moved on to", a.target().Label())
	}
	enter(a, "/connect One")
	if a.input.Text() != "/connect One" {
		t.Fatal("ran without a word")
	}
	a.input.SetText("")
	a.switchTarget()
	if a.target() != home {
		t.Error("no way on to the other host")
	}
}

// Turning merging on while looking at a host's window holds its line.
func TestMergingOverAHostWindowHoldsTheLine(t *testing.T) {
	a, h, _, _ := hostWindowApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.input.SetText("/remote list")
	a.mergeIrkki = true
	a.syncMerged()
	if !a.onConsole() || a.input.Text() != "/remote list" {
		t.Fatal("line lost", a.sel.name, a.input.Text())
	}
	enter(a, "/remote list")
	if a.input.Text() != "/remote list" || strings.Contains(consoleText(a), "Remotes ·") {
		t.Fatal("ran here", consoleText(a))
	}
	select {
	case got := <-h.changes:
		t.Fatal(got)
	default:
	}
}

// Something finishing late doesn't move the view from under a host, even with
// nothing typed yet.
func TestMergedViewStaysPut(t *testing.T) {
	a, _, root, _ := mergedApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.input.SetText("")
	a.connectProfile(core.Profile{ID: "late", Name: "late", Address: "127.0.0.1:1", Nick: "me"}, "")
	if !a.onConsole() || a.target() != root {
		t.Error("moved to", a.sel.name)
	}
}

// The same goes for a script's window or switch and a join of our own.
func TestMergedViewStaysPutForScriptsAndJoins(t *testing.T) {
	a, _, root, _ := mergedApp(t)
	a.mgr.Lock()
	a.input.SetText("")
	n := a.netOf(a.mgr.Add(core.Profile{ID: "own", Name: "own", Address: "127.0.0.1:1", Nick: "me"}))
	n.Open("#x")
	n.JoinFocus = "#x"
	a.mgr.OnOwnJoin(n.Network, "#x")
	a.mgr.Unlock()
	h := scriptHost{a}
	h.Switch("own", "#x")
	h.Query("own", "bob")
	h.WindowShow("s", "w")
	time.Sleep(300 * time.Millisecond)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if !a.onConsole() || a.target() != root {
		t.Error("moved to", a.sel.name)
	}
}

// An Enter in the same frame as the switch key is held either way round.
func TestEnterWithTheSwitchKey(t *testing.T) {
	a, _, _, _ := mergedApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.input.SetText("/remote list")
	a.keyActions()["switch_target"](a)
	a.submitInput()
	if a.input.Text() != "/remote list" || strings.Contains(consoleText(a), "Remotes ·") {
		t.Error("ran", consoleText(a))
	}
}

// A line typed for a host never reaches this computer's history through Help.
func TestHelpKeepsAHostLineOutOfHistoryHere(t *testing.T) {
	const line = "/join One #secret key"
	for name, typed := range map[string]bool{"typed before the drop": true, "typed after the drop": false} {
		t.Run(name, func(t *testing.T) {
			a, _, root, _ := mergedApp(t)
			a.mgr.Lock()
			defer a.mgr.Unlock()
			if typed {
				a.input.SetText(line)
			}
			a.mergeIrkki = false
			a.syncMerged()
			a.mergeIrkki = true
			enter(a, line) // held
			a.submit("/help remote")
			a.useHelp()
			if strings.Contains(strings.Join(a.console.view.history, "\n"), "secret") {
				t.Error("kept", a.console.view.history)
			}
			_ = root
		})
	}
}

// Coming back from Help to a host's line, a changed address, /go, a muted
// window and paging.
func TestMergedOddEnds(t *testing.T) {
	a, _, root, _ := mergedApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.input.SetText("")
	a.submit("/help remote")
	a.closeHelp()
	if !a.onConsole() {
		a.selectBuffer(nil, consoleView)
	}
	enter(a, "/remote list")
	if strings.Contains(consoleText(a), "Remotes ·") {
		t.Error("ran without a word after Help")
	}
	a.input.SetText("")
	a.switchTarget()
	a.switchTarget()
	if a.target() == nil {
		a.switchTarget()
	}
	v := &a.console.view
	v.pageHeight, v.list.Position.Offset = 100, 500
	a.historyView().list.Position.Offset = 7
	before := v.list.Position.Offset
	a.pageTranscript(-1)
	if v.list.Position.Offset >= before {
		t.Error("the list on screen did not move")
	}
	root.State.Buffer("Irkki").Add(core.Entry{Text: "unseen", Unread: true, Live: true})
	shown := a.consoleUnread()
	root.Profile.SetBufferFlag(root.State.Roster, "Irkki", core.FlagMute, true)
	if a.consoleUnread() >= shown {
		t.Error("a muted window counts", shown, a.consoleUnread())
	}
	root.view("Irkki").history = []string{"/connect old"}
	a.leaveOldHost("home", "https://elsewhere.example")
	if len(root.view("Irkki").history) != 0 {
		t.Error("the old host's history stayed")
	}
}

func TestGoIrkkiPrefersAChannelToAHostWindow(t *testing.T) {
	a, h, root, _ := hostWindowApp(t)
	h.Publish([]webbridge.Network{
		{ID: 1, Name: "alpha", Buffers: []webbridge.Buffer{{ID: 2, Target: 5, Name: "#irkki", OwnNick: "me"}}},
		{ID: 90, Name: "Irkki", Buffers: []webbridge.Buffer{{ID: 91, Status: true, Host: true, Name: "Irkki"}}},
	})
	until(t, a, "#irkki", func() bool {
		return slices.ContainsFunc(a.allBuffers(), func(r bufferRef) bool { return r.name == "#irkki" })
	})
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.selectBuffer(root, "Server")
	a.submit("/go irkki")
	if a.sel.name != "#irkki" {
		t.Error("landed on", a.sel.name)
	}
}
