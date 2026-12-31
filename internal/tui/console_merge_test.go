package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
)

// A remote with a host window, without a connection behind it.
func mergeRemote(name string, at time.Time) *network {
	n := &network{profile: core.Profile{ID: "remote:" + name, Name: name, Backend: "irkki"}, state: core.NewState(""), status: "connected", views: map[string]*bufferView{}}
	window := "irkki." + name + ".status"
	n.rememberMetadata(relay.Buffer{Name: window, Local: map[string]string{"type": "server", "host": "1", "server": "Irkki @ " + name}})
	n.state.Buffer("Server")
	n.rememberMetadata(relay.Buffer{Name: "irkki.#go", Local: map[string]string{"type": "channel", "server": "libera", "server_id": "1.0", "channel": "#go"}})
	n.state.Buffer("irkki.#go")
	// The same cursor on every host.
	n.state.Buffer(window).Add(core.Entry{ID: "irkki:1", RelayCursor: 1, At: at, Text: "signed in at " + name, Unread: true, Live: true, Upstream: true})
	return n
}

func TestMergedWindow(t *testing.T) {
	for _, classic := range []bool{true, false} {
		a, _ := vaultApp(t)
		t.Cleanup(a.cancel)
		home, lab := mergeRemote("home", time.Now().Add(-time.Minute)), mergeRemote("lab", time.Now())
		a.networks = []*network{home, lab}
		a.setClassic(classic)
		a.consoleAdd("local line")
		a.selectBuffer(selection{home, "irkki.home.status"})
		a.visual.MergeIrkki = true
		a.render()
		if a.selected != a.consoleSelection() {
			t.Fatal(classic, "stayed on a hidden row", a.selected.name)
		}
		for _, s := range a.jumpList() {
			if s.n != nil && s.n.isHostWindow(s.name) {
				t.Error(classic, "host row kept", s.name)
			}
		}
		text := a.chat.GetText(true)
		for _, want := range []string{"local line", "home  signed in at home", "lab   signed in at lab"} {
			if !strings.Contains(text, want) {
				t.Fatal(classic, "missing", want, text)
			}
		}
		if a.consoleUnread() != 0 {
			t.Error(classic, "unread", a.consoleUnread())
		}
		for _, e := range a.consoleNet.state.Buffer(consoleName).Entries {
			if strings.Contains(e.Text, "signed in") {
				t.Fatal("a remote's line was copied into this computer's window")
			}
		}
		sc := renderTo(a, 90, 16)
		t.Log("\n" + screenGrid(sc))
		sc.Fini()

		send := func(line string) {
			a.input.SetText("")
			a.send(line)
		}
		a.switchTarget()
		if a.inputTarget() != home || !strings.Contains(a.input.GetLabel(), "@home") {
			t.Fatal(classic, a.input.GetLabel())
		}
		// Nothing typed at a host runs here.
		for _, line := range []string{"/quit", "/set", "/remote disconnect home", "/web stop", "/relay stop", "/relay remove", "/disconnect", "/irkki relay stop", "hello", "//me", "/settings"} {
			send(line)
			if a.input.GetText() != line || a.relayAutoDone || a.ctx.Err() != nil || a.frontForm() != nil || home.status != "connected" {
				t.Error(classic, "ran here", line, a.statusBase)
			}
		}
		a.input.SetText("")
		a.switchTarget()
		if a.inputTarget() != lab {
			t.Fatal("second host")
		}
		a.switchTarget()
		if a.inputTarget() != nil || a.input.GetLabel() != "me ❯ " {
			t.Fatal("back here", a.input.GetLabel())
		}

		// A dropped link with a line typed: the first Enter runs nothing.
		a.switchTarget()
		a.input.SetText("/relay stop")
		a.lost(home, home.generation, errors.New("gone"))
		home.ctx = nil
		home.status = "disconnected"
		a.render()
		if a.inputTarget() != nil {
			t.Fatal("still typing to a dropped host")
		}
		send("/relay stop")
		if a.input.GetText() != "/relay stop" || a.relayAutoDone {
			t.Error("ran here after the drop", a.statusBase)
		}

		// Leaving the window resets, and holds a kept draft.
		a.input.SetText("")
		a.consoleTarget, a.targetGeneration = lab, lab.generation
		a.input.SetText("/relay stop")
		a.selectBuffer(selection{lab, "irkki.#go"})
		a.selectBuffer(a.consoleSelection())
		if a.inputTarget() != nil || !a.targetHeld {
			t.Error(classic, "kept the target after leaving", a.input.GetText())
		}

		a.visual.MergeIrkki = false
		a.chatCache = nil
		a.render()
		if !slices.ContainsFunc(a.jumpList(), func(s selection) bool { return s.n == lab && s.name == "irkki.lab.status" }) {
			t.Error(classic, "row not restored")
		}
		if strings.Contains(a.chat.GetText(true), "signed in at") {
			t.Error(classic, "remote lines stayed")
		}
	}
}

// Each way out of a host's prompt with a line typed for it. The line must not
// run here on the next Enter.
func TestMergedInputNeverRunsAHostLineHere(t *testing.T) {
	const line = "/relay clients"
	for name, leave := range map[string]func(*app, *network){
		// No render between the drop and Enter.
		"dropped link": func(_ *app, n *network) { n.generation++; n.status = "disconnected" },
		"merge off": func(a *app, _ *network) {
			a.visual.MergeIrkki = false
			a.render()
		},
		"split focus": func(a *app, n *network) {
			a.splitSelection = selection{n, "irkki.#go"}
			a.relayout()
			a.focusSplit()
			a.selectBuffer(a.consoleSelection())
		},
		"window hidden": func(a *app, n *network) {
			a.setHideIrkki(true)
			a.selectBuffer(selection{n, "irkki.#go"})
			a.setHideIrkki(false)
			a.selectBuffer(a.consoleSelection())
		},
	} {
		for _, classic := range []bool{true, false} {
			a, _ := vaultApp(t)
			t.Cleanup(a.cancel)
			home := mergeRemote("home", time.Now())
			a.networks = []*network{home}
			a.setClassic(classic)
			a.visual.MergeIrkki = true
			a.selectBuffer(a.consoleSelection())
			a.render()
			a.switchTarget()
			a.input.SetText(line)
			leave(a, home)
			// As the Enter handler does it.
			text := a.input.GetText()
			if text != line {
				t.Fatal(name, classic, "draft lost", text)
			}
			a.input.SetText("")
			a.send(text)
			if a.input.GetText() != line || strings.Contains(consoleText(a), "> /relay") {
				t.Error(name, classic, "ran here", a.statusBase, consoleText(a))
			}
		}
	}
}
