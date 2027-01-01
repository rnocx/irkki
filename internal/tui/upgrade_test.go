//go:build !noweb

package tui

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/upgrade"
)

func privateHome(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_DATA_HOME", "AppData"} {
		t.Setenv(key, dir)
	}
}

func resumeApp(t *testing.T, profiles []core.Profile) (*app, func(func()), func(string, func() bool)) {
	t.Helper()
	a, do, wait := runZNC(t)
	do(func() { a.persist, a.keychain, a.profiles = true, nil, core.CloneProfiles(profiles) })
	return a, do, wait
}

func find(a *app, id string) *network {
	for _, n := range a.networks {
		if n.profile.ID == id {
			return n
		}
	}
	return nil
}

func buffer(n *network, name string) *core.Buffer {
	if n == nil || n.state == nil {
		return nil
	}
	for _, b := range n.state.Buffers {
		if b.Name == name {
			return b
		}
	}
	return nil
}

// What was on the screen is on it again after the handoff, and the connection
// is made again with its channels.
func TestHandoffRestoresWhatWasThere(t *testing.T) {
	privateHome(t)
	address := welcomingServer(t)
	profiles := []core.Profile{
		{ID: "one", Name: "One", Address: address, Nick: "me", DisableTLS: true},
		{ID: "two", Name: "Two", Address: address, Nick: "me", DisableTLS: true},
	}
	old, do, wait := resumeApp(t, profiles)
	do(func() { old.connect(old.profiles[0], "", ""); old.connect(old.profiles[1], "", "") })
	wait("the connections", func() bool {
		return find(old, "one").status == "connected" && find(old, "two").status == "connected"
	})
	do(func() { find(old, "one").irc.Join("#go") })
	wait("the channel", func() bool { return buffer(find(old, "one"), "#go") != nil })
	var data []byte
	do(func() {
		one := find(old, "one")
		buffer(one, "#go").Add(core.Entry{ID: "x", Text: "<ann> before the upgrade", Unread: true})
		one.state.Buffer("ann").Add(core.Entry{Text: "<ann> private", Lock: otr.LockVerified, Personal: true})
		old.selectBuffer(selection{one, "#go"})
		old.input.SetText("half typed")
		old.view(selection{one, "ann"}).Draft = "to ann"
		old.disconnectNetwork(find(old, "two"))
		var err error
		if data, err = json.Marshal(old.handoff(true)); err != nil {
			t.Error(err)
		}
		for _, n := range old.networks {
			n.generation++
			if n.irc != nil {
				n.irc.Close()
			}
		}
	})

	a, do, wait := resumeApp(t, profiles)
	do(func() { a.takeOver(data); a.resume() })
	wait("the reconnect", func() bool {
		one := find(a, "one")
		return one != nil && one.status == "connected" && buffer(one, "#go") != nil && a.selected == (selection{one, "#go"})
	})
	do(func() {
		one, two := find(a, "one"), find(a, "two")
		if got := entryText(buffer(one, "#go")); strings.Count(got, "before the upgrade") != 1 {
			t.Error("#go", got)
		}
		private := buffer(one, "ann")
		if private == nil || private.Entries[0].Lock != otr.LockVerified || !private.Entries[0].Personal {
			t.Error("the private chat lost its marks", private)
			return
		}
		if a.input.GetText() != "half typed" || a.view(selection{one, "ann"}).Draft != "to ann" {
			t.Error("drafts", a.input.GetText(), a.view(selection{one, "ann"}).Draft)
		}
		if two == nil || two.status != "disconnected" || two.irc != nil {
			t.Error("a network you had disconnected was connected", two)
		}
		if !strings.Contains(consoleText(a), "Restarted") {
			t.Error(consoleText(a))
		}
		if a.pages.HasPage("dialog") {
			t.Error("asked something")
		}
	})
}

// A password only goes where it was already going, and only stays in memory.
func TestHandoffKeepsAPasswordToItsAddress(t *testing.T) {
	privateHome(t)
	old, do, _ := resumeApp(t, nil)
	var data []byte
	profile := core.Profile{ID: "one", Name: "One", Address: "127.0.0.1:1", Nick: "me", SASLUser: "me", DisableTLS: true}
	do(func() {
		old.networks = []*network{{profile: profile, state: core.NewState("me"), secret: "canary", status: "connected", joinKeys: map[string]string{"#a": "canary-key"}}}
		var err error
		if data, err = json.Marshal(old.handoff(true)); err != nil {
			t.Error(err)
		}
		old.networks = nil
	})
	moved := profile
	moved.Address = "127.0.0.1:2"
	a, do, _ := resumeApp(t, []core.Profile{moved})
	do(func() {
		a.takeOver(data)
		a.resume()
		n := find(a, "one")
		if n != nil && len(n.joinKeys) != 0 {
			t.Error("a channel key followed the server to another address")
		}
		if n == nil || n.secret != "" || n.status != "disconnected" {
			t.Error("the password followed the server to another address", n.secret, n.status)
			return
		}
		if !strings.Contains(allText(a), "isn't saved") {
			t.Error(allText(a))
		}
	})
}

// Only someone at this terminal can run /upgrade.
func TestUpgradeIsOnlyTyped(t *testing.T) {
	privateHome(t)
	checked := 0
	was := checkUpgrade
	checkUpgrade = func(context.Context) (upgrade.Candidate, error) {
		checked++
		return upgrade.Candidate{Path: "/x/irkki", Release: "9", Sum: "a", Current: "a"}, nil
	}
	t.Cleanup(func() { checkUpgrade = was })
	a, do, wait := resumeApp(t, nil)
	do(func() { a.dispatch("/upgrade"); a.dispatch("/irkki upgrade -force") })
	do(func() {
		if checked != 0 || a.upgrading {
			t.Error("ran from a script or a guest")
		}
	})
	do(func() { a.selectBuffer(selection{a.consoleNet, consoleName}); a.send("/upgrade") })
	wait("the answer", func() bool { return strings.Contains(consoleText(a), "Already running") })
	do(func() {
		if a.restart != nil || a.quitting {
			t.Error("restarted on the same build")
		}
	})
}

// Lines of our own are numbered, and the numbering carries on, or new ones
// would be taken for old ones and not shown.
func TestLinesSentAfterAnUpgradeShow(t *testing.T) {
	privateHome(t)
	profiles := []core.Profile{{ID: "one", Name: "One", Address: welcomingServer(t), Nick: "me", DisableTLS: true}}
	old, do, wait := resumeApp(t, profiles)
	do(func() { old.connect(old.profiles[0], "", "") })
	wait("the connection", func() bool { return find(old, "one").status == "connected" })
	do(func() { find(old, "one").irc.Join("#go") })
	wait("the channel", func() bool { return buffer(find(old, "one"), "#go") != nil })
	var data []byte
	do(func() {
		old.selectBuffer(selection{find(old, "one"), "#go"})
		old.send("first")
		old.send("second")
		var err error
		if data, err = json.Marshal(old.handoff(true)); err != nil {
			t.Error(err)
		}
		find(old, "one").generation++
		find(old, "one").irc.Close()
	})
	a, do, wait := resumeApp(t, profiles)
	do(func() { a.takeOver(data); a.resume() })
	wait("the reconnect", func() bool {
		n := find(a, "one")
		return n != nil && n.status == "connected" && a.selected == (selection{n, "#go"})
	})
	do(func() { a.send("third") })
	do(func() {
		got := entryText(buffer(find(a, "one"), "#go"))
		for _, line := range []string{"first", "second", "third"} {
			if !strings.Contains(got, line) {
				t.Errorf("%q is missing from %q", line, got)
			}
		}
	})
}

// Servers that never hang up don't keep the restart waiting for more than the
// one limit.
func TestGoodbyesGiveUp(t *testing.T) {
	if !upgrade.Supported {
		t.Skip("no /upgrade here")
	}
	privateHome(t)
	address := welcomingServer(t)
	profiles := []core.Profile{
		{ID: "one", Name: "One", Address: address, Nick: "me", DisableTLS: true},
		{ID: "two", Name: "Two", Address: address, Nick: "me", DisableTLS: true},
	}
	was, there := checkUpgrade, stillThere
	checkUpgrade = func(context.Context) (upgrade.Candidate, error) {
		return upgrade.Candidate{Path: "/x/irkki", Release: "9", Sum: "b", Current: "a"}, nil
	}
	stillThere = func(upgrade.Candidate) bool { return true }
	t.Cleanup(func() { checkUpgrade, stillThere = was, there })
	// The welcoming server ignores QUIT.
	a := newApp()
	screen := tcell.NewSimulationScreen("UTF-8")
	screen.Init()
	a.ui.SetScreen(screen)
	done := make(chan error, 1)
	go func() { done <- a.ui.Run() }()
	do := func(fn func()) { a.ui.QueueUpdateDraw(fn) }
	do(func() {
		a.persist, a.keychain, a.profiles = true, nil, core.CloneProfiles(profiles)
		a.connect(a.profiles[0], "", "")
		a.connect(a.profiles[1], "", "")
	})
	for connected, deadline := false, time.Now().Add(5*time.Second); !connected; time.Sleep(10 * time.Millisecond) {
		do(func() { connected = find(a, "one").status == "connected" && find(a, "two").status == "connected" })
		if time.Now().After(deadline) {
			t.Fatal("not connected")
		}
	}
	do(func() { a.upgradeCommand(nil) })
	select {
	case <-done:
	case <-time.After(8 * time.Second):
		t.Fatal("still waiting for the servers to hang up")
	}
	if a.restart == nil {
		t.Fatal("closed without anything to restart")
	}
	a.restart.Discard()
}

// A bouncer's networks aren't shown as connected when nothing will connect them.
func TestChildrenFollowTheirParent(t *testing.T) {
	privateHome(t)
	old, do, _ := resumeApp(t, nil)
	var data []byte
	parent := core.Profile{ID: "login", Name: "Soju", Address: "127.0.0.1:1", Nick: "me", Bouncer: "soju", DisableTLS: true}
	child := core.Profile{ID: "login/1", ParentID: "login", Name: "Net", Address: "127.0.0.1:1", Nick: "me", Bouncer: "soju", NetworkID: "1", DisableTLS: true}
	do(func() {
		old.networks = []*network{{profile: parent, state: core.NewState("me"), status: "disconnected"},
			{profile: child, state: core.NewState("me"), status: "waiting for bouncer"}}
		var err error
		if data, err = json.Marshal(old.handoff(true)); err != nil {
			t.Error(err)
		}
		old.networks = nil
	})
	a, do, _ := resumeApp(t, []core.Profile{parent, child})
	do(func() {
		a.takeOver(data)
		a.resume()
		if n := find(a, "login/1"); n == nil || n.status != "disconnected" {
			t.Error("the child", n)
			return
		}
	})
}

// A remote's draft, selection and split wait for its buffers, and only for the
// same address.
func TestRemoteDraftsComeBack(t *testing.T) {
	meta := relay.Buffer{Name: "irc.e.1.#go", ID: 7, Local: map[string]string{"server": "e.1", "type": "channel", "channel": "#go"}}
	for _, address := range []string{"http://127.0.0.1:1", "http://127.0.0.1:2"} {
		privateHome(t)
		other := relay.Buffer{Name: "irc.e.1.#dev", ID: 8, Local: map[string]string{"server": "e.1", "type": "channel", "channel": "#dev"}}
		shown := map[string]relay.Buffer{meta.Name: meta, other.Name: other}
		old, do, _ := resumeApp(t, nil)
		var data []byte
		do(func() {
			n := &network{profile: core.Profile{ID: "r", Name: "home", Backend: "irkki", Address: "http://127.0.0.1:1", DisableTLS: true},
				state: core.NewState("me"), status: "connected", shown: shown}
			n.state.Buffer(meta.Name)
			n.state.Buffer(other.Name)
			old.networks = []*network{n}
			old.selected, old.splitSelection, old.splitActive = selection{n, meta.Name}, selection{n, other.Name}, true
			old.input.SetText("for the guest")
			h := old.handoff(true)
			if h.RemotesStarted || len(h.Remotes) != 1 || len(h.Remotes[0].Drafts) != 2 {
				t.Errorf("%+v", h.Remotes)
			}
			var err error
			if data, err = json.Marshal(h); err != nil {
				t.Error(err)
			}
			old.networks, old.selected, old.splitSelection, old.splitActive = nil, selection{}, selection{}, false
		})
		a, do, _ := resumeApp(t, nil)
		do(func() {
			a.keychain = credentials.NewVault(filepath.Join(t.TempDir(), "none.enc"))
			a.takeOver(data)
			a.resume()
			p := core.Profile{ID: "r", Name: "home", Backend: "irkki", Address: address, DisableTLS: true, Nick: "me"}
			a.connectNetwork(p, "x", "", false)
			n := find(a, "r")
			n.state.Buffer(meta.Name)
			n.state.Buffer(other.Name)
			n.shown = shown
			a.returnDrafts(n)
			there := selection{n, meta.Name}
			draft := a.view(there).Draft
			if address != "http://127.0.0.1:1" {
				if draft != "" {
					t.Error("a draft followed the remote to another address", draft)
				}
				return
			}
			if draft != "for the guest" || a.selected != there || a.input.GetText() != "for the guest" || a.splitSelection != (selection{n, other.Name}) {
				t.Error("draft", draft, "selected", a.selected.name, "input", a.input.GetText(), "split", a.splitSelection.name)
			}
		})
	}
}

// A bouncer's networks come back with their lines once the login does.
func TestBouncerNetworksResume(t *testing.T) {
	privateHome(t)
	z := newZNCStub(t, "libera")
	z.keep(time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC), ":bob!b@h PRIVMSG tester :one")
	profile := core.Profile{ID: "z", Name: "ZNC", Address: z.ln.Addr().String(), Nick: "tester", SASLUser: "u", Bouncer: "znc", DisableTLS: true}
	old, do, wait := resumeApp(t, []core.Profile{profile})
	do(func() { old.connect(old.profiles[0], "secret", "") })
	wait("the network and its replay", func() bool {
		l := findNetwork(old, "z/libera")
		return l != nil && lineTexts(l, "bob") == "<bob> one"
	})
	var data []byte
	do(func() {
		child := findNetwork(old, "z/libera")
		old.selectBuffer(selection{child, "bob"})
		var err error
		if data, err = json.Marshal(old.handoff(true)); err != nil {
			t.Error(err)
		}
		for _, n := range old.networks {
			n.generation++
			if n.irc != nil {
				n.irc.Close()
			}
		}
	})
	a, do, wait := resumeApp(t, []core.Profile{profile})
	do(func() { a.takeOver(data); a.resume() })
	wait("the network again", func() bool {
		l := findNetwork(a, "z/libera")
		return l != nil && l.status == "connected" && a.selected == (selection{l, "bob"})
	})
	do(func() {
		if got := lineTexts(findNetwork(a, "z/libera"), "bob"); got != "<bob> one" {
			t.Error("lines", got)
		}
	})
	if z.sent("u/libera", "PASS :u/libera:secret") != 2 {
		t.Error("the network didn't sign in again")
	}
}

// What keeps an encrypted chat from guests stays when the lines can't.
func TestLeftBehindLinesStayProtected(t *testing.T) {
	kept := protectedMark([]core.Entry{{Text: "plain"}, {Text: "<ann> secret", Lock: otr.LockVerified}})
	if len(kept) != 1 || kept[0].Lock != otr.LockVerified || strings.Contains(kept[0].Text, "secret") {
		t.Fatal(kept)
	}
	if protectedMark([]core.Entry{{Text: "plain"}}) != nil {
		t.Fatal("kept a plain line")
	}
}
