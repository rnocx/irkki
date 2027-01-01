//go:build cgo && !ci && !noweb

package gioui

import (
	"os"
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/session"
)

func typed(a *App, line string) {
	a.input.SetText("")
	a.submit(line)
}

func TestLastBuffer(t *testing.T) {
	a, _, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.selectBuffer(alpha, "#go")
	for _, pane := range []string{consoleView, "", savedView, catchupView} {
		a.selectBuffer(nil, pane)
		a.keyActions()["last"](a)
		if a.sel.net != alpha || a.sel.name != "#go" {
			t.Fatal("back from", pane, a.sel.name)
		}
		a.keyActions()["last"](a)
		if a.sel.net != nil || a.sel.name != pane {
			t.Fatal("to", pane, a.sel.name)
		}
		a.selectBuffer(alpha, "#go")
	}
	a.hasPrev = false
	a.jumpLast()
	if a.sel.name != "#go" {
		t.Error("moved with nothing to go back to")
	}
}

// Leaving the merged window and coming back must not turn a host's line into
// one for this computer.
func TestLastBufferKeepsAHostLineHeld(t *testing.T) {
	a, h, _, _ := mergedApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.selectBuffer(nil, "")
	a.selectBuffer(nil, consoleView)
	a.switchTarget()
	a.input.SetText("/connect libera")
	a.jumpLast()
	a.jumpLast()
	if !a.onConsole() || a.input.Text() != "/connect libera" {
		t.Fatal("lost", a.input.Text())
	}
	a.submitInput()
	select {
	case got := <-h.changes:
		t.Fatal("sent", got)
	default:
	}
	if a.input.Text() != "/connect libera" || strings.Contains(consoleText(a), "> /connect") {
		t.Error("ran here", consoleText(a))
	}
}

func TestBufferNumbers(t *testing.T) {
	a, _, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	a.mgr.Lock()
	own := a.netOf(a.mgr.Add(core.Profile{ID: "own", Name: "own", Address: "127.0.0.1:1", Nick: "me"}))
	own.Open("#x")
	typed(a, "/numbers")
	if !a.showNumbers {
		t.Fatal("not shown")
	}
	check := func(why string) {
		t.Helper()
		refs := a.allBuffers()
		rows := 0
		for _, row := range a.sidebarRows() {
			if row.net == nil {
				continue
			}
			rows++
			if row.num < 1 || row.num > len(refs) || refs[row.num-1].net != row.net || !row.net.State.Roster.Same(refs[row.num-1].name, row.name) {
				t.Error(why, row.name, row.num)
			}
		}
		if rows == 0 {
			t.Error(why, "no rows")
		}
	}
	check("plain")
	alpha.collapsed = true
	check("collapsed")
	alpha.collapsed = false
	a.sidebarTabs = true
	a.selectBuffer(own, "#x")
	check("tabs")
	a.sidebarTabs = false
	refs := a.allBuffers()
	a.selectBuffer(nil, consoleView)
	a.keyActions()["buffer_2"](a)
	if a.sel.net != refs[1].net || a.sel.name != refs[1].name {
		t.Error("shortcut", a.sel.name)
	}
	typed(a, "/numbers off")
	for _, row := range a.sidebarRows() {
		if row.num != 0 {
			t.Error("still numbered")
		}
	}
	a.mgr.Unlock()
	a.saves.wait()
	cfg, err := os.ReadFile(configPath(t))
	if err != nil || strings.Contains(string(cfg), "show_numbers = true") {
		t.Error("saved", err)
	}
}

func TestDebugCommand(t *testing.T) {
	a, _, s := relayApp(t)
	core.DebugDisable() // another test may have left a trace open elsewhere
	t.Cleanup(core.DebugDisable)
	alpha := openChannel(t, a, s.URL)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	alpha.State.Buffer("#go").Append("a secret message")
	a.selectBuffer(nil, consoleView)
	typed(a, "/debug state")
	path, err := core.DebugPath()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "#go") || strings.Contains(string(data), "secret message") {
		t.Error(err, string(data))
	}
	typed(a, "/debug off")
	a.demo = true
	typed(a, "/debug on")
	a.demo = false
	if core.DebugOn() {
		t.Error("the demo traced")
	}
}

func TestVaultPassword(t *testing.T) {
	a, _, _ := relayApp(t)
	a.mgr.Lock()
	v := a.vault
	a.mgr.Unlock()
	if v == nil {
		t.Skip("no vault")
	}
	serve(t, a, "/server add one irc.example.org -nick=me", "Saved one")
	serve(t, a, "/server edit one -account=me", "")
	answer(t, a, "hunter2secret")
	until(t, a, "the save", func() bool { return !a.serverSaving })
	a.mgr.Lock()
	v.Lock()
	a.selectBuffer(nil, consoleView)
	typed(a, "/vault passwd")
	a.mgr.Unlock()
	answer(t, a, "a long master password") // unlock
	until(t, a, "the three fields", func() bool { return a.prompt != nil && len(a.prompt.fields) == 3 })
	change := func(current, next, repeat string) {
		a.mgr.Lock()
		defer a.mgr.Unlock()
		for i, value := range []string{current, next, repeat} {
			a.prompt.fields[i].editor.SetText(value)
		}
		a.submitPrompt()
	}
	change("a long master password", "another long one", "different")
	change("wrong", "another long one", "another long one")
	until(t, a, "the refusal", func() bool { return a.prompt != nil && !strings.HasPrefix(a.prompt.err, "Changing") })
	// Locked while the fields are open: unlocking brings them back.
	v.Lock()
	change("a long master password", "another long one", "another long one")
	until(t, a, "the unlock question", func() bool { return a.prompt != nil && len(a.prompt.fields) == 1 })
	answer(t, a, "a long master password")
	until(t, a, "the fields again", func() bool { return a.prompt != nil && len(a.prompt.fields) == 3 })
	change("a long master password", "another long one", "another long one")
	until(t, a, "the change", func() bool { return a.prompt == nil })
	v.Lock()
	if err := v.Unlock("another long one"); err != nil {
		t.Error(err)
	}
}

// The view stays in a host's own window too, and when the host is lost with
// nothing typed, the Enter that follows is still held.
func TestViewStaysWithAHost(t *testing.T) {
	a, _, root, _ := mergedApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	late := core.Profile{ID: "late", Name: "late", Address: "127.0.0.1:1", Nick: "me"}
	a.mergeIrkki = false
	a.syncMerged()
	a.selectBuffer(root, session.HostWindow)
	a.input.SetText("")
	a.connectProfile(late, "")
	if a.sel.net != root || a.sel.name != session.HostWindow {
		t.Error("left the host's window for", a.sel.name)
	}
	a.mergeIrkki = true
	a.selectBuffer(nil, consoleView)
	a.typing.held = false
	a.switchTarget()
	if a.target() == nil {
		t.Fatal("no host")
	}
	a.typing.current = func() bool { return false }
	a.connectProfile(late, "")
	if !a.onConsole() || !a.typing.held {
		t.Error("moved to", a.sel.name)
	}
}

func TestChatDraftsAndWeeChatDebug(t *testing.T) {
	a, _, _ := relayApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	n := a.netOf(a.mgr.Add(core.Profile{ID: "wc", Name: "wc", Backend: "weechat", Address: "ws://127.0.0.1:1/api", Nick: "me"}))
	for _, line := range []string{"//mysql -password=x is wrong", "/me types -pass=foo", "/msg bob run it with -password=foo"} {
		a.selectBuffer(n, "Server")
		a.input.SetText(line)
		a.selectBuffer(nil, consoleView)
		a.selectBuffer(n, "Server")
		if a.input.Text() != line {
			t.Error("lost", line)
		}
	}
	typed(a, "/debug set core 1")
	for _, e := range n.State.Buffer("Server").Entries {
		if strings.Contains(e.Text, "Usage: /debug") {
			t.Error("refused here", e.Text)
		}
	}
}

// A host that stops sharing its window moves the view and holds the Enter. A
// connect finishing after that leaves both alone.
func TestViewStaysAfterTheHostWindowCloses(t *testing.T) {
	a, _, root, _ := mergedApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.mergeIrkki = false
	a.syncMerged()
	a.selectBuffer(root, session.HostWindow)
	a.input.SetText("/disconnect libera")
	a.mgr.OnRelayClosing(root.Network, session.HostWindow)
	a.connectProfile(core.Profile{ID: "late", Name: "late", Address: "127.0.0.1:1", Nick: "me"}, "")
	// The relay has no Server row, so the Irkki window stands in for it.
	if !a.onConsole() || !a.typing.held {
		t.Error("moved to", a.sel.name)
	}
}

func TestDebugVariableAndWeeChatIrkkiDebug(t *testing.T) {
	core.DebugDisable()
	t.Cleanup(core.DebugDisable)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("IRKKI_DEBUG", "1")
	a, _, _ := relayApp(t)
	// Again, now that the folder the trace goes in exists: Windows can't delete
	// an open file.
	t.Cleanup(core.DebugDisable)
	a.demo = true
	a.traceFromEnv()
	if core.DebugOn() {
		t.Fatal("the demo traced")
	}
	a.demo = false
	a.traceFromEnv()
	if !core.DebugOn() {
		t.Fatal("not tracing")
	}
	core.DebugDisable()
	a.mgr.Lock()
	defer a.mgr.Unlock()
	n := a.netOf(a.mgr.Add(core.Profile{ID: "wc", Name: "wc", Backend: "weechat", Address: "ws://127.0.0.1:1/api", Nick: "me"}))
	a.selectBuffer(n, "Server")
	typed(a, "/irkki debug state")
	if !core.DebugOn() {
		t.Error("/irkki debug did nothing here")
	}
}
