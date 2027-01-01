//go:build cgo && !ci && !noweb

package gioui

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/command"
	"github.com/rnocx/irkki/internal/core"
)

func consoleText(a *App) string { return strings.Join(a.console.buf.Lines, "\n") }

// Nothing typed in the Irkki window is sent to a network, and no command there
// breaks for want of one.
func TestConsoleSendsNothing(t *testing.T) {
	a, h, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	// /debug below opens a file, which Windows can't delete while it is open.
	// Cleanups run last first, so this closes it before the folder goes.
	t.Cleanup(core.DebugDisable)
	// /config would open the file in an editor.
	opener := openFile
	openFile = func(string) error { return nil }
	t.Cleanup(func() { openFile = opener })
	a.mgr.Lock()
	defer a.mgr.Unlock()
	lines := len(alpha.State.Buffer("#go").Lines) + len(alpha.State.Buffer("Server").Lines)
	a.selectBuffer(nil, consoleView)
	for _, line := range []string{"hello", "//hello", "/me waves", "/msg ann hi", "/irkki msg ann hi", "/query ann", "/part", "/disconnect", "/reconnect"} {
		a.input.SetText("")
		a.submit(line)
		if a.input.Text() != line || !a.onConsole() {
			t.Fatal(line, a.input.Text())
		}
	}
	for _, name := range command.Names(true) {
		// These open the password store or wait on the system.
		if name == "/vault" || name == "/script" || name == "/share" {
			continue
		}
		a.input.SetText("")
		for _, line := range []string{name, name + " ann", name + " #go x"} {
			a.selectBuffer(nil, consoleView)
			a.dlg, a.prompt = nil, nil
			a.submit(line)
		}
	}
	select {
	case got := <-h.sent:
		t.Fatal("sent", got)
	case got := <-h.changes:
		t.Fatal("changed the host", got)
	default:
	}
	if got := len(alpha.State.Buffer("#go").Lines) + len(alpha.State.Buffer("Server").Lines); got != lines {
		t.Error("wrote into another buffer", alpha.State.Buffer("#go").Lines, alpha.State.Buffer("Server").Lines)
	}
}

// Output marks the window unread until it is looked at, and a password typed
// by mistake is neither kept nor repeated.
func TestConsoleKeepsRemoteOutput(t *testing.T) {
	a, h, s := relayApp(t)
	openChannel(t, a, s.URL)
	before, err := os.ReadFile(configPath(t))
	if err != nil {
		t.Fatal(err)
	}
	a.mgr.Lock()
	a.noteRemotes()
	a.noteRemotes()
	if n := strings.Count(consoleText(a), "[home] Connected to home"); n != 1 || a.console.buf.Unread == 0 {
		t.Error("connection noted", n, a.console.buf.Unread)
	}
	a.mgr.Focused = true
	a.selectBuffer(nil, consoleView)
	if a.console.buf.Unread != 0 {
		t.Error("still unread")
	}
	a.input.SetText("half typed")
	a.selectBuffer(nil, "")
	a.selectBuffer(nil, consoleView)
	if a.input.Text() != "half typed" {
		t.Error("draft lost", a.input.Text())
	}
	a.input.SetText("")
	a.submit("/remote run home networks")
	a.submit("/remote run home connect hunter2")
	a.submit("/remote run home server add x irc.example.org hunter2")
	a.submit("/remote run nobody status")
	a.mgr.Unlock()
	until(t, a, "the answers", func() bool {
		text := consoleText(a)
		return strings.Contains(text, "home · Host networks") && strings.Contains(text, "nobody is not connected")
	})
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if history := strings.Join(a.console.view.history, "\n"); strings.Contains(history, "server add") {
		t.Error("kept", history)
	}
	a.historyStep(-1)
	if a.input.Text() != "/remote run nobody status" {
		t.Error("history", a.input.Text())
	}
	a.hideRows.irkki = true
	lines := len(a.console.buf.Lines)
	a.consoleAdd("unseen")
	if len(a.console.buf.Lines) != lines {
		t.Error("kept while hidden")
	}
	select {
	case got := <-h.sent:
		t.Fatal("sent", got)
	default:
	}
	if after, err := os.ReadFile(configPath(t)); err != nil || string(after) != string(before) {
		t.Error("the configuration changed", err)
	}
}

// /remote run changes a host's network and server from here, and its hints name
// commands that act on that host.
func TestRemoteRunChanges(t *testing.T) {
	a, h, s := relayApp(t)
	openChannel(t, a, s.URL)
	for line, want := range map[string]string{
		"/remote run home disconnect One":                      "disconnect p-one",
		"/remote run home server add two irc.example.org":      "add  two irc.example.org",
		"/remote run home server edit One -host=x.example.org": "",
	} {
		a.mgr.Lock()
		a.selectBuffer(nil, consoleView)
		a.submit(line)
		a.mgr.Unlock()
		if want != "" {
			if got := <-h.changes; got != want {
				t.Fatal(got)
			}
		}
		until(t, a, "the answer", func() bool { return len(a.hostBusy) == 0 })
	}
	until(t, a, "the hint", func() bool { return strings.Contains(consoleText(a), "/remote run home connect two") })
}

// The ways round the window's own input are shut too.
func TestConsoleSideDoors(t *testing.T) {
	a, _, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.selectBuffer(nil, consoleView)
	a.input.SetText("hello there")
	a.submitInput()
	if a.input.Text() != "hello there" || !strings.Contains(consoleText(a), "Nothing is sent") {
		t.Error("chat text lost", a.input.Text(), consoleText(a))
	}
	if a.statusNetwork() != nil {
		t.Error("the footer would act on", a.statusNetwork().Label())
	}
	a.input.SetText("")
	a.submit("/help disconnect")
	a.useHelp()
	if !a.onConsole() {
		t.Error("help left the window for", a.sel.name)
	}
	a.consoleAdd("a needle here")
	a.openSearch(false, "")
	a.search.ed.SetText("needle")
	a.runFind()
	if len(a.search.rows) != 1 {
		t.Fatal(a.search.status)
	}
	a.openSearchRow(a.search.rows[0])
	a.input.SetText("")
	// An answer to a request typed in a chat stays with that chat.
	asked := selection{alpha, "#go"}
	a.answerAt(asked, []string{"done elsewhere"})
	if !strings.Contains(strings.Join(alpha.State.Buffer("#go").Lines, "\n"), "done elsewhere") {
		t.Error("answer lost", alpha.State.Buffer("#go").Lines)
	}
	// A question never takes a line that is being typed.
	p := a.runPlace(a.netOf(alpha.Parent), "home")
	a.input.SetText("half typed")
	if p.here() {
		t.Error("would ask over a typed line")
	}
	if got := p.hint("/server list | remove NAME"); !strings.HasPrefix(got, "/remote run home server list") {
		t.Error(got)
	}
}

func TestSensitiveLine(t *testing.T) {
	for _, line := range []string{
		"/vault hunter2", "/remote ad home https://x.example hunter2", "/remote connect home hunter2",
		"/remote add home https://x.example", "/relay password hunter2", "/relay add home hunter2", "/web password hunter2", "/irkki remote add x y", "/remote run home server ad x h -password=hunter2",
		"/remote run home server -password=hunter2 edit One", "/remote run home server add x irc.example.org",
		"/remote run home status hunter2",
	} {
		if !sensitiveLine(line) {
			t.Error("kept", line)
		}
	}
	for _, line := range []string{
		"/vault lock", "/remote list", "/remote connect home", "/remote autoconnect home on", "/remote run home networks",
		"/remote run home disconnect One", "/remote run home join One #go", "/remote run home server list", "/join #go", "hello",
	} {
		if sensitiveLine(line) {
			t.Error("dropped", line)
		}
	}
}

// A join or a connection that arrives late leaves a half-typed line where it is.
func TestConsoleKeepsItsLine(t *testing.T) {
	a, _, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.selectBuffer(nil, consoleView)
	a.input.SetText("half typed")
	a.mgr.OnOwnJoin(alpha.Network, "#go")
	a.connectProfile(core.Profile{ID: "late", Name: "late", Address: "127.0.0.1:1", Nick: "me"}, "")
	if !a.onConsole() || a.input.Text() != "half typed" {
		t.Error("moved to", a.sel.name, a.input.Text())
	}
}

// Saving a password in the demo never opens the password store.
func TestDemoFormLeavesTheStore(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	store := a.store
	n := a.netOf(a.mgr.Network("demo-libera"))
	a.openConnect(n.Profile.ID)
	a.connect.form.remember.Value = true
	a.connect.form.pass.SetText("hunter2")
	a.flushForm(true, nil)
	a.mgr.Unlock()
	// Opening a store happens off this goroutine.
	time.Sleep(200 * time.Millisecond)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if a.prompt != nil || a.store != store {
		t.Error("opened the password store")
	}
}

// With a name, /disconnect is taken from the Irkki window.
func TestConsoleDisconnectNamesAServer(t *testing.T) {
	a, _ := clockApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.mgr.Add(core.Profile{ID: "one", Name: "Libera", Address: "127.0.0.1:1", Nick: "me"})
	a.selectBuffer(nil, consoleView)
	a.submit("/disconnect libera")
	if !a.onConsole() || a.input.Text() == "/disconnect libera" {
		t.Fatal("refused", a.input.Text())
	}
	var said []string
	for _, e := range a.console.buf.Entries {
		said = append(said, e.Text)
	}
	if !strings.Contains(strings.Join(said, "\n"), "Libera is not connected") {
		t.Fatal(said)
	}
}
