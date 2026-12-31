package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
)

func flatRemote(name string) *network {
	n := &network{profile: core.Profile{ID: "remote:" + name, Name: name, Backend: "irkki"}, state: core.NewState(""), status: "connected", views: map[string]*bufferView{}}
	n.state.Buffer("Server")
	for buffer, meta := range map[string]map[string]string{
		"irkki.e.1.status": {"type": "server", "server": "libera", "server_id": "1.0", "channel": "libera"},
		"irkki.e.1.2":      {"type": "channel", "server": "libera", "server_id": "1.0", "channel": "#go"},
	} {
		n.rememberMetadata(relay.Buffer{Name: buffer, Local: meta})
		n.state.Buffer(buffer)
	}
	n.state.Buffer("irkki.e.1.2").Add(core.Entry{Text: "scrollback line", Live: true})
	return n
}

func TestRemoteNetworksListedBesideLocal(t *testing.T) {
	for _, classic := range []bool{true, false} {
		a, _ := vaultApp(t)
		t.Cleanup(a.cancel)
		local := &network{profile: core.Profile{ID: "local", Name: "libera"}, state: core.NewState("me"), status: "connected", views: map[string]*bufferView{}}
		local.state.Buffer("Server")
		home, lab := flatRemote("home"), flatRemote("lab")
		empty := &network{profile: core.Profile{ID: "remote:empty", Name: "empty", Backend: "irkki"}, state: core.NewState(""), status: "connecting", views: map[string]*bufferView{}}
		empty.state.Buffer("Server")
		a.networks = []*network{local, home, lab, empty}
		a.setClassic(classic)
		a.render()
		screen := func() string {
			sc := renderTo(a, 90, 20)
			defer sc.Fini()
			return screenGrid(sc)
		}
		first := screen()
		t.Log("\n" + first)
		if strings.Contains(first, "@") || strings.Contains(first, "home") {
			t.Fatal(classic, "says where a network is from", first)
		}
		for _, want := range []string{"libera", "#go", "empty · connec"} {
			if !strings.Contains(first, want) {
				t.Fatal(classic, "missing", want, first)
			}
		}
		chat := selection{home, "irkki.e.1.2"}
		a.selectBuffer(chat)
		a.input.SetText("half typed")
		before := a.jumpList()
		if slices.Contains(before, selection{home, "Server"}) || a.place(chat) != "libera / #go" {
			t.Error(classic, "home row", a.place(chat))
		}

		// The link drops: the chat stays, and Enter sends nothing.
		home.ctx = a.ctx
		a.lost(home, home.generation, errors.New("gone"))
		a.render()
		down := screen()
		if a.selected != chat || a.input.GetText() != "half typed" || !strings.Contains(down, "libera · ") {
			t.Fatal(classic, a.selected.name, a.input.GetText(), down)
		}
		if after := a.jumpList(); !slices.Equal(before, after) {
			t.Error(classic, "rows moved", len(before), len(after))
		}
		if !strings.Contains(a.chat.GetText(true), "scrollback line") {
			t.Error(classic, "scrollback gone")
		}
		a.input.done(tcell.KeyEnter)
		if a.input.GetText() != "half typed" {
			t.Error(classic, "offline line left the input", a.statusBase)
		}

		// The Server buffer is reached through the Irkki window.
		a.input.SetText("")
		a.selectBuffer(selection{home, "Server"})
		if a.selected != a.consoleSelection() {
			t.Error(classic, "Server selected", a.selected.name)
		}
		a.selectBuffer(chat)
		a.setHideIrkki(true)
		a.render()
		a.selectBuffer(selection{home, "Server"})
		if a.selected != (selection{home, "Server"}) || !strings.Contains(screen(), "home · ") {
			t.Error(classic, "row not restored", a.selected.name)
		}
		a.setHideIrkki(false)
		a.render()
		if a.selected != a.consoleSelection() {
			t.Error(classic, "stayed on a row that is gone", a.selected.name)
		}
	}
}

// A chat that goes away must not leave the next Enter to run a line that was
// waiting in the Irkki window, and a user working there isn't taken back.
func TestMovedHomeKeepsLinesInPlace(t *testing.T) {
	for _, classic := range []bool{true, false} {
		a, n := draftGuest(t, classic)
		a.visual.HideIrkki = false
		window(t, a, n, "one", hostChannel(1, "Libera", "#go"), hostChannel(2, "Libera", "#c"))
		a.selectBuffer(a.consoleSelection())
		a.input.SetText("/relay stop")
		goName := named(t, n, "Libera", "#go")
		a.selectBuffer(selection{n, goName})
		a.input.SetText("hello")

		window(t, a, n, "one", hostChannel(2, "Libera", "#c"))
		if a.selected != a.consoleSelection() || a.input.GetText() != "/relay stop" || !a.targetHeld {
			t.Fatal(classic, a.selected.name, a.input.GetText(), a.targetHeld)
		}
		// A restart or a channel that returns takes an idle user back.
		window(t, a, n, "one", hostChannel(1, "Libera", "#go"), hostChannel(2, "Libera", "#c"))
		if a.selected.name != goName || a.input.GetText() != "hello" {
			t.Error(classic, "not taken back", a.selected.name, a.input.GetText())
		}
		if a.targetHeld {
			t.Error(classic, "the window stays held after the user is taken back")
		}
		if a.view(a.consoleSelection()).Draft != "/relay stop" {
			t.Error(classic, "window draft lost")
		}

		window(t, a, n, "one", hostChannel(2, "Libera", "#c"))
		a.input.SetText("")
		a.send("/help me")
		window(t, a, n, "one", hostChannel(1, "Libera", "#go"), hostChannel(2, "Libera", "#c"))
		if a.selected.n == n {
			t.Error(classic, "pulled out of the window in use", a.selected.name)
		}
	}
}

// The next-buffer and next-unread keys get past what has no row.
func TestRemoteWithoutRowsDoesNotTrapNavigation(t *testing.T) {
	for _, classic := range []bool{true, false} {
		a, _ := vaultApp(t)
		t.Cleanup(a.cancel)
		empty, home := flatRemote("empty"), flatRemote("home")
		empty.state.Buffers = empty.state.Buffers[:0]
		empty.state.Buffer("Server").Add(core.Entry{Text: "Connection lost", Unread: true})
		empty.metadata, empty.shown = nil, nil
		a.networks = []*network{empty, home}
		a.setClassic(classic)
		a.render()
		a.selectBuffer(a.consoleSelection())
		seen := map[selection]bool{}
		for range 8 {
			a.jumpRelative(1)
			seen[a.selected] = true
		}
		if !seen[selection{home, "irkki.e.1.2"}] {
			t.Error(classic, "stuck before the next remote", a.selected.name)
		}
		chat := home.state.Buffer("irkki.e.1.2")
		chat.Unread = 1
		a.selectBuffer(a.consoleSelection())
		a.nextUnread(false)
		if a.selected != (selection{home, "irkki.e.1.2"}) {
			t.Error(classic, "next unread", a.selected.name)
		}
		// A remote disconnected on purpose is closed from one of its chats.
		home.ctx, home.status = nil, "disconnected"
		a.closeBuffer()
		if slices.Contains(a.networks, home) {
			t.Error(classic, "cannot be cleared", a.statusBase)
		}
	}
}

func TestMovedHomeKeepsTheChosenTarget(t *testing.T) {
	a, n := draftGuest(t, true)
	a.visual.HideIrkki, a.visual.MergeIrkki = false, true
	lab := mergeRemote("lab", time.Now())
	a.networks = append(a.networks, lab)
	window(t, a, n, "one", hostChannel(1, "Libera", "#go"))
	a.selectBuffer(selection{n, named(t, n, "Libera", "#go")})
	window(t, a, n, "one")
	a.switchTarget()
	if a.inputTarget() != lab {
		t.Fatal("no target", a.statusBase)
	}
	window(t, a, n, "one", hostChannel(1, "Libera", "#go"))
	if a.selected != a.consoleSelection() || a.inputTarget() != lab {
		t.Fatal("moved away from the chosen host", a.selected.name)
	}
}

func TestOfflineQueryOpensNothing(t *testing.T) {
	a, _ := vaultApp(t)
	t.Cleanup(a.cancel)
	home := flatRemote("home")
	home.status = "disconnected"
	a.networks = []*network{home}
	a.selectBuffer(selection{home, "irkki.e.1.2"})
	before := len(home.state.Buffers)
	a.send("/query bob")
	if len(home.state.Buffers) != before || a.input.GetText() != "/query bob" {
		t.Fatal(len(home.state.Buffers), a.input.GetText(), a.statusBase)
	}
}

func TestRemoteLetGoLeavesNoLoneRow(t *testing.T) {
	a, _ := vaultApp(t)
	t.Cleanup(a.cancel)
	home := flatRemote("home")
	home.state.Buffers, home.metadata, home.shown = home.state.Buffers[:0], nil, nil
	home.state.Buffer("Server")
	a.networks = []*network{home}
	row := func() bool {
		a.render()
		return slices.Contains(a.jumpList(), selection{home, "Server"})
	}
	for _, status := range []string{"connecting", "reconnect stopped"} {
		home.status = status
		if !row() {
			t.Error("row missing while", status)
		}
	}
	home.status = "disconnected"
	if row() {
		t.Error("row kept after a disconnect")
	}
}

// A remote can be removed before any buffer has been opened.
func TestRemovingARemoteWithNothingSelected(t *testing.T) {
	a, v := vaultApp(t)
	t.Cleanup(a.cancel)
	if err := v.Create("a long master password"); err != nil {
		t.Fatal(err)
	}
	home := flatRemote("home")
	home.profile.ID = "remote:home"
	a.networks = []*network{home}
	a.selected = selection{}
	a.remoteCommand([]string{"remove", "home"})
	if slices.Contains(a.networks, home) {
		t.Fatal("still listed", a.statusBase)
	}
}
