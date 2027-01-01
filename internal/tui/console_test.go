package tui

import (
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/core"
)

func consoleText(a *app) string {
	var out strings.Builder
	for _, e := range a.consoleNet.state.Buffer(consoleName).Entries {
		out.WriteString(e.Text + "\n")
	}
	return out.String()
}

func consoleFixture(t *testing.T) (*app, *network) {
	a, n := workflowFixture(t)
	a.visual.HideIrkki = false
	a.render()
	return a, n
}

func TestConsoleOutputOnlyMarksUnread(t *testing.T) {
	a, n := consoleFixture(t)
	a.input.SetText("half written")

	a.reportBlock("Relay list", []string{"Listener    127.0.0.1:9000"}, "fallback")

	if a.selected != (selection{n, "Server"}) || a.input.GetText() != "half written" {
		t.Fatal("moved away", a.selected.name, a.input.GetText())
	}
	if a.consoleUnread() != 2 || !strings.Contains(a.statusBase, "Irkki window") {
		t.Fatal(a.consoleUnread(), a.statusBase)
	}
	for _, other := range a.networks {
		if other == a.consoleNet || len(other.state.Buffer("Server").Entries) > 0 {
			t.Fatal("output reached a network")
		}
	}
	a.selectBuffer(a.consoleSelection())
	a.render()
	if a.consoleUnread() != 0 || !strings.Contains(a.chat.GetText(true), "127.0.0.1:9000") {
		t.Fatal("not shown or still unread", a.consoleUnread(), a.chat.GetText(true))
	}
}

func TestConsoleSendsNothing(t *testing.T) {
	a, _ := consoleFixture(t)
	a.selectBuffer(a.consoleSelection())
	for _, line := range []string{"hello", "//hello", "/me waves", "/part", "/upload x", "/disconnect", "/query ann"} {
		a.dispatch(line)
		if a.statusBase != consoleChat || a.input.GetText() != line {
			t.Fatal(line, a.statusBase, a.input.GetText())
		}
	}
	a.input.SetText("")
	a.pasteText("one\ntwo")
	if a.input.GetText() != "" {
		t.Fatal("pasted", a.input.GetText())
	}
	// These have no network to act on and must not crash.
	for _, line := range []string{"/join #go", "/nick other", "/whois ann", "/topic", "/names", "/away", "/close", "/clear"} {
		a.dispatch(line)
	}
}

func TestConsoleHidden(t *testing.T) {
	a, _ := workflowFixture(t)
	a.render()
	a.reportBlock("Relay list", []string{"row"}, "all on one line")
	if a.statusBase != "all on one line" || consoleText(a) != "" {
		t.Fatal(a.statusBase, consoleText(a))
	}
}

func TestCommandEchoKeepsSecretsOut(t *testing.T) {
	for _, line := range []string{
		"/relay password hunter2secret", "/relay hunter2secret", "/relay stop hunter2secret",
		"/relay add api 9000 hunter2secret", "/web password hunter2secret",
		"/remote add home https://user:hunter2secret@example.com", "/remote add home example hunter2secret",
		"/remote connect hunter2secret!", "/relay disconnect hunter2secret",
	} {
		cmd, args, ok := localAccess(line)
		if got := commandEcho(cmd, args); !ok || strings.Contains(got, "hunter2secret") {
			t.Error(line, got)
		}
	}
	for line, want := range map[string]string{
		"/relay":                    "> /relay",
		"/relay LIST":               "> /relay list",
		"/relay disconnect 2":       "> /relay disconnect 2",
		"/remote autoconnect a on":  "> /remote autoconnect a on",
		"/remote add a http://h:90": "> /remote add a …",
	} {
		cmd, args, _ := localAccess(line)
		if got := commandEcho(cmd, args); got != want {
			t.Errorf("%s: %q, want %q", line, got, want)
		}
	}
}

func TestConsoleRecordsRemoteState(t *testing.T) {
	a, _ := consoleFixture(t)
	n := &network{profile: core.Profile{ID: "remote:home", Name: "home", Backend: "irkki"}, state: core.NewState(""), closed: map[string]bool{}}
	a.networks = append(a.networks, n)
	for _, step := range []struct{ status, reason string }{
		{"connecting", ""}, {"connected", ""}, {"connected", ""}, {"retry in 2s", ""},
		{"retry in 4s", "connection refused"}, {"retry in 8s", "connection refused"}, {"connected", ""},
	} {
		n.status, n.connectionError = step.status, step.reason
		a.noteRemotes()
	}
	want := "[home] connected\n[home] disconnected\n[home] connection refused\n[home] connected\n"
	if got := consoleText(a); got != want {
		t.Fatalf("%q", got)
	}
}

func TestEchoLeavesOutCertificatePaths(t *testing.T) {
	args := []string{"add", "tls.api", "9000", "/home/x/cert.pem", "/home/x/key.pem"}
	if !relayArgsValid(args[1:]) {
		t.Skip("built without relay hosting")
	}
	got := commandEcho("/relay", args)
	if got != "> /relay add tls.api 9000 …" {
		t.Error(got)
	}
}

// The window has no network of its own, so /disconnect there names one.
func TestConsoleDisconnectsByName(t *testing.T) {
	a := newApp()
	t.Cleanup(a.cancel)
	p := core.Profile{ID: "one", Name: "Libera Chat", Address: "127.0.0.1:1", Nick: "me"}
	n := &network{profile: p, state: core.NewState("me"), status: "connected"}
	a.profiles, a.networks = []core.Profile{p}, []*network{n}
	a.selectBuffer(a.consoleSelection())
	a.dispatch("/disconnect")
	if n.status != "connected" {
		t.Fatal("bare /disconnect picked a network")
	}
	a.input.SetText("")
	a.dispatch("/disconnect libera chat")
	if n.status != "disconnected" {
		t.Fatal("still", n.status, a.statusBase)
	}
}
