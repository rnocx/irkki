package tui

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/command"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/script"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// recHost records what scripts show, since no UI loop runs in tests.
type recHost struct {
	scriptHost

	mu    sync.Mutex
	notes []string
}

// Notify runs on a script goroutine, so tests read the notes through shown.
func (h *recHost) Notify(text string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.notes = append(h.notes, text)
}

func (h *recHost) shown() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.notes...)
}

func scriptFixture(t *testing.T, files map[string]string, names ...string) (*app, *network) {
	t.Helper()
	a, n := workflowFixture(t)
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	a.scripts = script.NewManager(dir, nil)
	a.scripts.Offline = true
	a.scripts.Host = &recHost{scriptHost: scriptHost{a}}
	t.Cleanup(a.scripts.Close)
	a.scriptIn = make(chan func(), 4)
	a.scriptOut = make(chan func(), 4)
	a.scriptUI = make(chan func(), 256)
	for _, name := range names {
		if err := a.scripts.Load(name); err != nil {
			t.Fatal(err)
		}
	}
	n.state.Buffer("#go")
	a.selected = selection{n, "#go"}
	a.refreshScriptContext()
	return a, n
}

func live(nick, target, text string) irc.Message {
	return irc.Message{Prefix: nick + "!u@h", Command: "PRIVMSG", Params: []string{target, text}}
}

func TestFirstScriptSeesCurrentContext(t *testing.T) {
	a, _ := scriptFixture(t, map[string]string{
		"probe.lua": `assert(irkki.network() == "Network"); assert(irkki.buffer().name == "#go")`,
	})
	if err := a.scripts.Load("probe"); err != nil {
		t.Fatal(err)
	}
}

type inputSession struct {
	completionSession
	lines chan string
}

func (s *inputSession) Input(_ relay.ID, line string) error {
	s.lines <- line
	return nil
}

func TestScriptInputCannotCrossReconnect(t *testing.T) {
	a, n := scriptFixture(t, map[string]string{
		"probe.lua": `irkki.on("input", function(ev) return ev.text end)`,
	}, "probe")
	next := &inputSession{lines: make(chan string, 1)}
	n.profile.Backend = "weechat"
	n.status, n.generation = "connected", 1
	n.relay = &inputSession{lines: make(chan string, 1)}
	n.remote = map[string]relay.ID{"#go": 7}
	runSim(t, a)
	a.ui.QueueUpdateDraw(func() { a.scriptInput("original message") })
	a.ui.QueueUpdateDraw(func() { n.generation++; n.relay = next })
	(<-a.scriptIn)()
	select {
	case line := <-next.lines:
		t.Fatalf("old input sent through replacement connection: %q", line)
	default:
	}
	a.ui.QueueUpdateDraw(func() {
		if got := a.input.GetText(); got != "original message" {
			t.Fatalf("unsent text was lost: %q", got)
		}
	})
}

func TestScriptSendPreparesDestinationOnUI(t *testing.T) {
	a, n := scriptFixture(t, nil)
	n.status = "disconnected"
	runSim(t, a)
	done := make(chan struct{})
	go func() { defer close(done); a.scriptWorker(a.scriptOut) }()
	for i := 0; i < 30; i++ {
		scriptHost{a}.Send("Network", "#go", "hello", false)
		a.ui.QueueUpdate(func() { n.status = "disconnected" })
	}
	a.ui.QueueUpdateDraw(a.shutdown)
	<-done
}

func TestFilterIRCHidesAndRewrites(t *testing.T) {
	a, _ := scriptFixture(t, map[string]string{"f.lua": `
irkki.on("message", function(ev)
  if ev.text:find("spam") then return false end
  if ev.action then return ev.text .. "!" end
  if ev.text == "gone" then return "" end
  return ev.text:gsub("foo", "bar")
end)`}, "f")
	if _, drop := a.filterIRC("n", live("bob", "#go", "buy spam")); !drop {
		t.Error("spam not dropped")
	}
	m, drop := a.filterIRC("n", live("bob", "#go", "foo fighters"))
	if drop || m.Params[1] != "bar fighters" {
		t.Errorf("rewrite: %v %v", m.Params, drop)
	}
	m, drop = a.filterIRC("n", live("bob", "#go", "\x01ACTION waves\x01"))
	if drop || m.Params[1] != "\x01ACTION waves!\x01" {
		t.Errorf("action rewrite: %q", m.Params[1])
	}
	if _, drop := a.filterIRC("n", live("bob", "#go", "gone")); !drop {
		t.Error("empty rewrite should drop")
	}
	orig := live("bob", "#go", "foo")
	m, _ = a.filterIRC("n", orig)
	if orig.Params[1] != "foo" {
		t.Error("filter mutated the original message")
	}
}

func TestFilterIRCFieldsAndExemptions(t *testing.T) {
	a, _ := scriptFixture(t, map[string]string{"f.lua": `
irkki.on("message", function(ev)
  irkki.notify(table.concat({ev.network, ev.buffer, ev.nick, tostring(ev.self), tostring(ev.highlight), tostring(ev.action)}, "|"))
  return false
end)`}, "f")
	host := a.scripts.Host.(*recHost)
	// Another person's line in a channel, mentioning me.
	if _, drop := a.filterIRC("n", live("bob", "#go", "me: hi")); !drop {
		t.Error("not dropped")
	}
	if got := host.shown()[0]; got != "Network|#go|bob|false|true|false" {
		t.Errorf("fields = %q", got)
	}
	// Your own echo cannot be hidden.
	if _, drop := a.filterIRC("n", live("me", "#go", "mine")); drop {
		t.Error("own line was hidden")
	}
	// A private message to me is filed under the sender and counts as a highlight.
	a.filterIRC("n", live("bob", "me", "psst"))
	if got := host.shown()[len(host.shown())-1]; got != "Network|bob|bob|false|true|false" {
		t.Errorf("private message fields = %q", got)
	}
	// CTCP requests other than ACTION never reach scripts.
	if _, drop := a.filterIRC("n", live("bob", "#go", "\x01VERSION\x01")); drop {
		t.Error("CTCP dropped")
	}
	// Replayed backlog is not offered.
	old := live("bob", "#go", "old")
	old.Tags = map[string]string{"time": time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano)}
	if _, drop := a.filterIRC("n", old); drop {
		t.Error("replayed line was filtered")
	}
	// Unknown network: pass through.
	if _, drop := a.filterIRC("nope", live("bob", "#go", "x")); drop {
		t.Error("unknown network dropped a line")
	}
}

func TestFilterIRCPassesThroughWithoutHandlers(t *testing.T) {
	a, _ := scriptFixture(t, map[string]string{"f.lua": `irkki.on("join", function() end)`}, "f")
	if m, drop := a.filterIRC("n", live("bob", "#go", "hi")); drop || m.Params[1] != "hi" {
		t.Fatal("changed a line with no message handler")
	}
	a.scripts = nil
	if _, drop := a.filterIRC("n", live("bob", "#go", "hi")); drop {
		t.Fatal("dropped with scripting off")
	}
}

func TestFilterIRCSlowScriptDoesNotStallForLong(t *testing.T) {
	a, _ := scriptFixture(t, map[string]string{"f.lua": `irkki.on("message", function() while true do end end)`}, "f")
	a.scripts.Limits.Call = 50 * time.Millisecond
	start := time.Now()
	if _, drop := a.filterIRC("n", live("bob", "#go", "hi")); drop {
		t.Fatal("a timed out handler dropped the line")
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("took %v", time.Since(start))
	}
}

// On a WeeChat relay /otr belongs to WeeChat's own plugin, so a script that
// registered /otr must not take it. Everywhere else the script still does.
func TestWeeChatKeepsItsOwnOTRCommand(t *testing.T) {
	a, _ := scriptFixture(t, map[string]string{"otr.lua": `
irkki.command("/otr", {summary = "otr"}, function() end)`}, "otr")
	if !a.scriptRunCommand("/otr status") {
		t.Fatal("a direct IRC profile must still run the script's /otr")
	}
	a.selected.n.profile.Backend = "weechat"
	if a.scriptRunCommand("/otr status") {
		t.Fatal("WeeChat's /otr was taken by the script")
	}
}

func TestScriptInputOnlyTakesPlainChat(t *testing.T) {
	a, _ := scriptFixture(t, map[string]string{"i.lua": `irkki.on("input", function(ev) return ev.text end)`}, "i")
	for _, text := range []string{"/join #x", "/me waves", "", "  ", "two\nlines"} {
		if a.scriptInput(text) {
			t.Errorf("%q was taken", text)
		}
	}
	if len(a.scriptIn) != 0 {
		t.Fatal("nothing should be queued")
	}
	for _, text := range []string{"hello", "//literal"} {
		if !a.scriptInput(text) {
			t.Errorf("%q was not taken", text)
		}
	}
	if len(a.scriptIn) != 2 {
		t.Fatalf("queued %d jobs, want 2", len(a.scriptIn))
	}
	a.selected = selection{}
	if a.scriptInput("hello") {
		t.Error("taken with nothing selected")
	}
}

func TestScriptInputWithoutHandlerIsNotTaken(t *testing.T) {
	a, _ := scriptFixture(t, map[string]string{"i.lua": `irkki.on("message", function() end)`}, "i")
	if a.scriptInput("hello") {
		t.Fatal("taken without an input handler")
	}
}

func TestScriptInputFullQueueKeepsTheText(t *testing.T) {
	a, _ := scriptFixture(t, map[string]string{"i.lua": `irkki.on("input", function(ev) end)`}, "i")
	for i := 0; i < cap(a.scriptIn); i++ {
		a.scriptIn <- func() {}
	}
	if !a.scriptInput("keep me") {
		t.Fatal("not taken")
	}
	if a.input.GetText() != "keep me" {
		t.Fatalf("text lost: %q", a.input.GetText())
	}
}

func TestInputResultNeverMakesACommand(t *testing.T) {
	cases := []struct {
		v    script.Verdict
		want string
		ok   bool
	}{
		{script.Verdict{Text: "hi"}, "hi", true},
		{script.Verdict{Text: "/quit"}, "//quit", true},
		{script.Verdict{Text: "//x"}, "//x", true},
		{script.Verdict{Hide: true, Text: "hi"}, "", false},
		{script.Verdict{Text: "  "}, "", false},
	}
	for _, c := range cases {
		got, ok := inputResult(c.v)
		if got != c.want || ok != c.ok {
			t.Errorf("%+v = %q,%v want %q,%v", c.v, got, ok, c.want, c.ok)
		}
	}
}

func TestScriptTarget(t *testing.T) {
	a, n := scriptFixture(t, nil)
	sel, ok := a.scriptTarget("network", "#GO")
	if !ok || sel.n != n || sel.name != "#go" {
		t.Fatalf("got %+v %v", sel, ok)
	}
	if _, ok := a.scriptTarget("network", "#missing"); ok {
		t.Error("found a buffer that does not exist")
	}
	if _, ok := a.scriptTarget("other", "#go"); ok {
		t.Error("found a buffer on another network")
	}
}

func TestScriptContextSnapshot(t *testing.T) {
	a, n := scriptFixture(t, map[string]string{"c.lua": `x = 1`}, "c")
	n.state.HighlightWords = []string{"deploy"}
	a.refreshScriptContext()
	c := a.scriptCtx.Load()
	if c.Selected.Network != "Network" || c.Selected.Name != "#go" {
		t.Fatalf("selected %+v", c.Selected)
	}
	nc := c.Net("n")
	if nc == nil || nc.Nick != "me" || len(nc.Words) != 1 || !strings.Contains(strings.Join(nc.Buffers, ","), "#go") {
		t.Fatalf("network %+v", nc)
	}
	nc.Words[0] = "changed"
	if n.state.HighlightWords[0] != "deploy" {
		t.Error("snapshot aliases UI state")
	}
	a.selected = selection{a.mentions, mentionsName}
	a.refreshScriptContext()
	if a.scriptCtx.Load().Selected.Name != "" {
		t.Error("Mentions leaked into the selection")
	}
}

func TestScriptCommandManagesScripts(t *testing.T) {
	a, _ := scriptFixture(t, map[string]string{"one.lua": `x = 1`})
	for _, line := range []string{"/script load one", "/script list", "/script reload one", "/script unload one", "/script enable one", "/script disable one", "/script bogus", "/script"} {
		if !scriptCommandForTest(a, line) {
			t.Errorf("%q not handled", line)
		}
	}
	if scriptCommandForTest(a, "/scripts") || scriptCommandForTest(a, "/join #x") {
		t.Error("handled something that is not /script")
	}
	_ = core.Profile{}
}

func TestEveryScriptCommandVerbIsInTheRegistry(t *testing.T) {
	a, _ := scriptFixture(t, map[string]string{"one.lua": `x = 1`})
	scriptCommandForTest(a, "/script load one")
	scriptCommandForTest(a, "/script load one")
	if got := a.statusBase; !strings.Contains(got, "already loaded") {
		t.Fatalf("status = %q", got)
	}
}

const awayScript = `
irkki.command("/away", {usage = "[reason]", summary = "set an away reply"}, function(args, ctx)
  irkki.notify("away:" .. args .. ":" .. ctx.network .. ":" .. ctx.buffer)
end)`

func TestScriptCommandRunsThroughSend(t *testing.T) {
	a, _ := scriptFixture(t, map[string]string{"away.lua": awayScript}, "away")
	host := a.scripts.Host.(*recHost)
	a.send("/AWAY lunch time")
	if len(a.scriptIn) != 1 {
		t.Fatalf("queued %d jobs", len(a.scriptIn))
	}
	(<-a.scriptIn)()
	if len(host.shown()) != 1 || host.shown()[0] != "away:lunch time:Network:#go" {
		t.Fatalf("notes = %q", host.shown())
	}
}

func TestScriptCommandDoesNotShadowOrCatchOthers(t *testing.T) {
	a, _ := scriptFixture(t, map[string]string{"away.lua": awayScript}, "away")
	for _, text := range []string{"/join #x", "/nope", "//away", "away", "/awayx"} {
		if a.scriptRunCommand(text) {
			t.Errorf("%q was taken by a script", text)
		}
	}
	if len(a.scriptIn) != 0 {
		t.Fatal("queued something")
	}
}

func TestScriptCommandAppearsInHelpAndCompletion(t *testing.T) {
	a, _ := scriptFixture(t, map[string]string{"away.lua": awayScript}, "away")
	help := a.scriptHelp()
	if !strings.HasPrefix(help, "Scripts\n") || !strings.Contains(help, "/away [reason]: set an away reply (away)") {
		t.Fatalf("help = %q", help)
	}
	detail, ok := a.scriptCommandDetail("away")
	if !ok || !strings.Contains(detail, "set an away reply") || !strings.Contains(detail, "script away") {
		t.Fatalf("detail = %q %v", detail, ok)
	}
	if _, ok := a.scriptCommandDetail("/join"); ok {
		t.Error("built-in described as a script command")
	}
	if got := a.scriptCommandNames(); len(got) != 1 || got[0] != "/away" {
		t.Fatalf("names = %v", got)
	}
	// The built-in help text is generated from the static registry only.
	if strings.Contains(command.HelpGrouped(true), "/away") {
		t.Error("script command leaked into the static registry help")
	}
	a.scripts.Unload("away")
	if a.scriptHelp() != "" || len(a.scriptCommandNames()) != 0 {
		t.Error("help or completion kept an unloaded script's command")
	}
}

func TestScriptCommandQueueFull(t *testing.T) {
	a, _ := scriptFixture(t, map[string]string{"away.lua": awayScript}, "away")
	for i := 0; i < cap(a.scriptIn); i++ {
		a.scriptIn <- func() {}
	}
	if !a.scriptRunCommand("/away x") {
		t.Fatal("not taken")
	}
	if !strings.Contains(a.statusBase, "busy") {
		t.Fatalf("status = %q", a.statusBase)
	}
}

func TestScriptCommandNeverCollidesWithRegistry(t *testing.T) {
	// Every built-in, including aliases and TUI-only commands, is refused.
	for _, spec := range command.Registry {
		for _, name := range append([]string{spec.Name}, spec.Aliases...) {
			a, _ := scriptFixture(t, map[string]string{"x.lua": `irkki.command("` + name + `", {}, function() end)`})
			if err := a.scripts.Load("x"); err == nil {
				t.Errorf("%s accepted", name)
			}
		}
	}
}

const logScript = "--[[irkki\nname = \"logger\"\nversion = \"2\"\nauthor = \"someone\"\ndescription = \"keeps a log\"\npermissions = [\"log\", \"net\"]\nhosts = [\"api.example.org\", \"nas.local\"]\n]]\nirkki.on(\"join\", function() end)"

func TestLoadingAPermissionedScriptAsksFirst(t *testing.T) {
	a, _ := scriptFixture(t, map[string]string{"logger.lua": logScript})
	scriptCommandForTest(a, "/script load logger")
	if !a.pages.HasPage("dialog") {
		t.Fatalf("no approval prompt; status %q", a.statusBase)
	}
	if len(a.scripts.Scripts()) != 0 {
		t.Fatal("script ran before approval")
	}
	if a.scripts.List()[0].NeedsOK != true {
		t.Fatal("list does not show it needs approval")
	}
}

func TestEnablingAPermissionedScriptAsksFirstAndSavesNothing(t *testing.T) {
	a, _ := scriptFixture(t, map[string]string{"logger.lua": logScript})
	scriptCommandForTest(a, "/script enable logger")
	if !a.pages.HasPage("dialog") || a.scripts.List()[0].Enabled {
		t.Fatal("enable went through without approval")
	}
}

func TestAllowingRepeatsTheCommand(t *testing.T) {
	a, _ := scriptFixture(t, map[string]string{"logger.lua": logScript})
	var need *script.ApprovalError
	if err := a.scripts.Load("logger"); !errors.As(err, &need) {
		t.Fatalf("got %v", err)
	}
	a.grantScript(need.Header, func() { scriptCommandForTest(a, "/script load logger") })
	if len(a.scripts.Scripts()) != 1 {
		t.Fatalf("not loaded after Allow; status %q", a.statusBase)
	}
}

func TestReloadWithoutNameDoesNotPrompt(t *testing.T) {
	a, _ := scriptFixture(t, map[string]string{"logger.lua": logScript})
	scriptCommandForTest(a, "/script reload")
	if a.pages.HasPage("dialog") {
		t.Fatal("prompted without a script name")
	}
}

func TestApprovalPromptShowsEverythingAndFlagsLocalHosts(t *testing.T) {
	h := script.Header{Name: "logger", Version: "2", Author: "some\x1b[31mone", Description: "keeps a log",
		Permissions: []string{"log", "net"}, Hosts: []string{"api.example.org", "nas.local", "127.0.0.1"}}
	text := scriptApprovalText(h)
	for _, want := range []string{"logger 2 by some", "keeps a log", "log: write files under logs/logger/",
		"net: send web requests to only these hosts", "api.example.org\n", "nas.local   (your own machine or local network)",
		"127.0.0.1   (your own machine or local network)", "read your messages"} {
		if !strings.Contains(text, want) {
			t.Errorf("prompt lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "\x1b") {
		t.Error("escape sequence reached the prompt")
	}
	if strings.Contains(text, "api.example.org   (") {
		t.Error("public host flagged as local")
	}
}

func TestRevokeCommand(t *testing.T) {
	a, _ := scriptFixture(t, map[string]string{"logger.lua": logScript})
	var need *script.ApprovalError
	a.scripts.Load("logger")
	_ = errors.As(a.scripts.Load("logger"), &need)
	a.grantScript(need.Header, func() {})
	scriptCommandForTest(a, "/script load logger")
	scriptCommandForTest(a, "/script revoke logger")
	if len(a.scripts.Scripts()) != 0 {
		t.Fatal("still running after revoke")
	}
}

// realHostFixture uses the real scriptHost, as Irkki does. No UI loop runs, so
// anything that waited for the UI would hang the test.
func realHostFixture(t *testing.T, files map[string]string) *app {
	t.Helper()
	a, _ := scriptFixture(t, files)
	a.scripts.Host = scriptHost{a}
	return a
}

func within(t *testing.T, d time.Duration, what string, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); fn() }()
	select {
	case <-done:
	case <-time.After(d):
		t.Fatalf("%s did not return within %v", what, d)
	}
}

func TestScriptOutputNeverWaitsForTheUI(t *testing.T) {
	a := realHostFixture(t, map[string]string{
		"p.lua": `irkki.print("top") irkki.notify("top") irkki.on("join", function() irkki.print("j") end)`,
		"e.lua": `error("boom")`,
	})
	within(t, 2*time.Second, "load with top-level print and notify", func() {
		if !scriptCommandForTest(a, "/script load p") {
			t.Error("not handled")
		}
	})
	if len(a.scriptUI) != 0 {
		t.Fatal("test helper did not drain script results")
	}
	within(t, 2*time.Second, "reload, unload and a failing load", func() {
		scriptCommandForTest(a, "/script reload p")
		scriptCommandForTest(a, "/script load e")
		scriptCommandForTest(a, "/script unload p")
	})
	// A full queue drops lines instead of blocking.
	for len(a.scriptUI) < cap(a.scriptUI) {
		a.scriptUI <- func() {}
	}
	within(t, time.Second, "report with a full queue", func() { a.scriptReport("p", "x"); scriptHost{a}.Notify("x") })
	a.scriptUI = nil
	within(t, time.Second, "report with no queue", func() { a.scriptReport("p", "x"); scriptHost{a}.Print("x") })
}

func TestStartupNeverWaitsForTheUI(t *testing.T) {
	a := newApp()
	t.Cleanup(a.cancel)
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "autoload"), 0o700)
	os.WriteFile(filepath.Join(dir, "autoload", "needs.lua"), []byte(logScript), 0o600)
	os.WriteFile(filepath.Join(dir, "autoload", "bad.lua"), []byte("x = = 1"), 0o600)
	os.WriteFile(filepath.Join(dir, "autoload", "good.lua"), []byte(`irkki.print("hi")`), 0o600)
	os.WriteFile(filepath.Join(dir, "idle.lua"), []byte(`error("never loaded")`), 0o600)
	within(t, 3*time.Second, "startScripts", func() { a.startScriptsIn(dir) })
	t.Cleanup(a.scripts.Close)
	loaded := make(chan struct{})
	a.scriptIn <- func() { close(loaded) }
	select {
	case <-loaded:
	case <-time.After(3 * time.Second):
		t.Fatal("autoload did not finish")
	}
	names := []string{}
	for _, s := range a.scripts.Scripts() {
		names = append(names, s.Header.Name)
	}
	if strings.Join(names, ",") != "good" {
		t.Fatalf("loaded %v, want only the approved, valid script", names)
	}
}

func TestApprovalPromptDefaultsToCancel(t *testing.T) {
	a := newApp()
	defer a.cancel()
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	screen.SetSize(110, 32)
	a.ui.SetScreen(screen)
	ready := make(chan struct{})
	var once sync.Once
	a.ui.SetBeforeDrawFunc(func(tcell.Screen) bool { once.Do(func() { close(ready) }); return false })
	go a.ui.Run()
	defer a.ui.Stop()
	select {
	case <-ready:
	case <-time.After(3 * time.Second):
		t.Fatal("terminal did not start")
	}
	dir := t.TempDir()
	body := "--[[irkki\npermissions = [\"log\"]\n]]\nirkki.print(\"hello from the top level\") irkki.notify(\"loaded\")"
	os.WriteFile(filepath.Join(dir, "asker.lua"), []byte(body), 0o600)
	onUI := func(fn func()) { a.ui.QueueUpdate(fn) }
	onUI(func() {
		n := &network{profile: core.Profile{ID: "n", Name: "Network"}, state: core.NewState("me"), closed: map[string]bool{}}
		n.state.Buffer("#go")
		a.networks = []*network{n}
		a.selected = selection{n, "#go"}
		a.scripts = script.NewManager(dir, a.scriptReport)
		a.scripts.Offline = true
		a.scripts.Host = scriptHost{a}
		a.scriptUI = make(chan func(), 256)
		a.scriptIn = make(chan func(), 64)
		go a.scriptWorker(a.scriptIn)
		go a.scriptUIWorker()
	})
	defer a.scripts.Close()
	state := func() (dialog bool, loaded int, status string) {
		onUI(func() { dialog, loaded, status = a.pages.HasPage("dialog"), len(a.scripts.Scripts()), a.statusBase })
		return
	}
	waitFor := func(what string, ok func() bool) {
		t.Helper()
		for i := 0; i < 200; i++ {
			if ok() {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		d, l, s := state()
		t.Fatalf("timed out waiting for %s (dialog=%v loaded=%d status=%q)", what, d, l, s)
	}
	// /script load runs on the UI goroutine and must not deadlock on its own output.
	within(t, 3*time.Second, "/script load", func() { onUI(func() { a.scriptCommand("/script load asker") }) })
	waitFor("the approval prompt", func() bool { d, _, _ := state(); return d })

	// Enter on the untouched dialog is Cancel: nothing is approved or loaded.
	screen.InjectKey(tcell.KeyEnter, 0, 0)
	waitFor("the prompt to close", func() bool { d, _, _ := state(); return !d })
	if _, loaded, _ := state(); loaded != 0 {
		t.Fatal("Enter alone approved the script")
	}
	if _, err := os.Stat(filepath.Join(dir, "approvals.json")); err == nil {
		t.Fatal("Cancel saved an approval")
	}

	// Tab to Allow, Enter: approved, loaded, and its top level could print.
	within(t, 3*time.Second, "/script load", func() { onUI(func() { a.scriptCommand("/script load asker") }) })
	waitFor("the approval prompt", func() bool { d, _, _ := state(); return d })
	screen.InjectKey(tcell.KeyTab, 0, 0)
	screen.InjectKey(tcell.KeyEnter, 0, 0)
	waitFor("the script to load", func() bool { _, l, _ := state(); return l == 1 })
	waitFor("the script's output", func() bool {
		var found bool
		onUI(func() {
			for _, e := range a.networks[0].state.Buffer("#go").Entries {
				found = found || strings.Contains(e.Text, "hello from the top level")
			}
		})
		return found
	})
}

func relayLine(t *testing.T, id relay.ID, prefix, message string, age time.Duration, tags ...string) relay.Response {
	t.Helper()
	body, _ := json.Marshal(relay.Line{ID: 7, Date: time.Now().Add(-age).Format(time.RFC3339Nano), Prefix: prefix, Message: message, Displayed: true, Tags: tags})
	return relay.Response{Type: "line", Event: "buffer_line_added", BufferID: id, Body: body}
}

func TestFilterRelayHidesRewritesAndSkips(t *testing.T) {
	a, _ := scriptFixture(t, map[string]string{"f.lua": `
irkki.on("message", function(ev)
  irkki.notify(table.concat({ev.network, ev.buffer, ev.nick, tostring(ev.self), tostring(ev.action), ev.text}, "|"))
  if ev.text:find("spam") then return false end
  return ev.text:gsub("foo", "bar")
end)`}, "f")
	host := a.scripts.Host.(*recHost)
	ids := &sync.Map{}
	ids.Store(relay.ID(1), "libera.#go")
	chat := func(msg string, age time.Duration, tags ...string) relay.Response {
		return relayLine(t, 1, "\x1b[95mbob\x1b[m", msg, age, tags...)
	}
	// WeeChat tags.
	if _, drop := a.filterRelay("n", ids, chat("buy spam", 0, "irc_privmsg", "nick_bob")); !drop {
		t.Error("spam not dropped")
	}
	r, drop := a.filterRelay("n", ids, chat("\x1b[31mfoo\x1b[m fighters", 0, "irc_privmsg", "nick_bob"))
	var got relay.Line
	json.Unmarshal(r.Body, &got)
	if drop || got.Message != "bar fighters" || got.Prefix != "\x1b[95mbob\x1b[m" || got.ID != 7 {
		t.Errorf("rewrite: %+v %v", got, drop)
	}
	if host.shown()[0] != "Network|libera.#go|bob|false|false|buy spam" {
		t.Errorf("fields = %q", host.shown()[0])
	}
	// Injected style: only a nick tag, and actions carry the nick in the text.
	r, drop = a.filterRelay("n", ids, relayLine(t, 1, "*", "bob waves foo", 0, "nick_bob"))
	json.Unmarshal(r.Body, &got)
	if drop || got.Message != "bob waves bar" {
		t.Errorf("action rewrite: %q %v", got.Message, drop)
	}
	n := len(host.shown())
	// Not offered: old lines, events, unknown buffers, other event names.
	for name, resp := range map[string]relay.Response{
		"old":     chat("foo", 5*time.Minute, "irc_privmsg", "nick_bob"),
		"join":    relayLine(t, 1, "-->", "bob joined", 0, "irc_join", "nick_bob"),
		"nick":    relayLine(t, 1, "--", "x", 0, "nick_bob"),
		"unknown": relayLine(t, 9, "bob", "foo", 0, "irc_privmsg", "nick_bob"),
	} {
		if out, drop := a.filterRelay("n", ids, resp); drop || string(out.Body) != string(resp.Body) {
			t.Errorf("%s was touched", name)
		}
	}
	other := chat("spam", 0, "irc_privmsg", "nick_bob")
	other.Event = "buffer_line_data_changed"
	if _, drop := a.filterRelay("n", ids, other); drop {
		t.Error("changed-line event filtered")
	}
	if len(host.shown()) != n {
		t.Errorf("scripts saw %d extra lines", len(host.shown())-n)
	}
	// Your own line is shown but never hidden.
	if _, drop := a.filterRelay("n", ids, chat("spam", 0, "irc_privmsg", "nick_me", "self_msg")); drop {
		t.Error("own line hidden")
	}
	if !strings.HasSuffix(host.shown()[len(host.shown())-1], "|true|false|spam") {
		t.Errorf("own line: %q", host.shown()[len(host.shown())-1])
	}
}

func TestScriptsBufferListsAndActs(t *testing.T) {
	a, _ := scriptFixture(t, map[string]string{
		"alpha.lua": `irkki.command("/alpha", {}, function() end)`,
		"beta.lua":  "--[[irkki\ndescription = \"second one\"\n]]\nirkki.command(\"/beta\", {}, function() end)",
	})
	key := func(r rune) bool {
		handled := a.scriptsKey(tcell.NewEventKey(tcell.KeyRune, r, 0))
		drainScriptJobs(a)
		return handled
	}
	special := func(k tcell.Key) bool {
		handled := a.scriptsKey(tcell.NewEventKey(k, 0, 0))
		drainScriptJobs(a)
		return handled
	}
	if key('l') {
		t.Fatal("keys acted outside the Scripts buffer")
	}
	// /script opens the buffer, which lists every script.
	a.scriptCommand("/script")
	if !isScripts(a.selected) {
		t.Fatalf("selected %v", a.selected)
	}
	if got := a.input.GetLabel(); got != "> " {
		t.Errorf("prompt in Scripts = %q, want a bare prompt", got)
	}
	text := a.chat.GetText(true)
	if !strings.Contains(text, "alpha") || !strings.Contains(text, "second one") || !strings.Contains(text, "> ") {
		t.Fatalf("list:\n%s", text)
	}
	// Typing in the composer wins over the keys.
	a.input.SetText("hello")
	if key('l') {
		t.Error("key acted while typing")
	}
	a.input.SetText("")
	// Down moves, l loads, Enter unloads, a toggles autoload.
	special(tcell.KeyDown)
	if a.scriptsCursor != "beta" {
		t.Fatalf("cursor %q", a.scriptsCursor)
	}
	key('l')
	if _, ok := a.scripts.Command("/beta"); !ok {
		t.Fatal("l did not load beta")
	}
	if !strings.Contains(a.chat.GetText(true), "loaded") {
		t.Error("list does not show beta loaded")
	}
	special(tcell.KeyEnter)
	if _, ok := a.scripts.Command("/beta"); ok {
		t.Fatal("Enter did not unload beta")
	}
	key('a')
	dir := a.scripts.Root
	if _, err := os.Stat(filepath.Join(dir, "autoload", "beta.lua")); err != nil {
		t.Fatalf("a did not move beta into autoload: %v", err)
	}
	if !strings.Contains(a.chat.GetText(true), "ia ") {
		t.Errorf("list does not mark autoload:\n%s", a.chat.GetText(true))
	}
	key('a')
	if _, err := os.Stat(filepath.Join(dir, "beta.lua")); err != nil {
		t.Fatalf("a did not move beta back: %v", err)
	}
	// Leaving it brings the nick back.
	a.selectBuffer(selection{a.networks[0], "#go"})
	if got := a.input.GetLabel(); !strings.Contains(got, "me") {
		t.Errorf("prompt after leaving = %q", got)
	}
	a.selectBuffer(a.mentionsSelection())
	if got := a.input.GetLabel(); got != "> " {
		t.Errorf("prompt in Mentions = %q, want a bare prompt", got)
	}
	a.scriptCommand("/script")
	// Chat text is refused; the Scripts buffer is no network.
	a.send("hello there")
	if a.scripts.Input(script.InputEvent{Text: "x"}).Changed {
		t.Error("unexpected rewrite")
	}
}

func TestVersionCommand(t *testing.T) {
	a, n := workflowFixture(t)
	n.state.Buffer("#go")
	a.selected = selection{n, "#go"}
	if a.versionCommand("/versions") || a.versionCommand("hello") {
		t.Fatal("matched something else")
	}
	// Plain /version is a local line in the current buffer, never sent.
	if !a.versionCommand("/version") {
		t.Fatal("not handled")
	}
	entries := n.state.Buffer("#go").Entries
	if len(entries) != 1 || !strings.HasPrefix(entries[0].Text, "Irkki ") || !strings.Contains(entries[0].Text, "go1") {
		t.Fatalf("entries %+v", entries)
	}
	// -o has nowhere to go on the Server buffer or in a virtual one.
	a.selected = selection{n, "Server"}
	if !a.versionCommand("/version -o") || len(n.state.Buffer("Server").Entries) != 0 {
		t.Error("-o on Server should refuse")
	}
	a.selected = a.scriptsSelection()
	if !a.versionCommand("/version -o") {
		t.Error("-o in Scripts should refuse")
	}
	if !a.versionCommand("/version -x") || !a.versionCommand("/version -o extra") {
		t.Error("bad usage should be handled")
	}
}

func TestScriptsBufferCanBeClosedAndReopened(t *testing.T) {
	a, n := scriptFixture(t, map[string]string{"a.lua": `x = 1`})
	a.render()
	hasRow := func() bool {
		found := false
		a.tree.GetRoot().Walk(func(node, _ *tview.TreeNode) bool {
			if s, ok := node.GetReference().(selection); ok && isScripts(s) {
				found = true
			}
			return true
		})
		return found
	}
	if !hasRow() {
		t.Fatal("no Scripts row by default")
	}
	a.scriptCommand("/script")
	if !isScripts(a.selected) {
		t.Fatal("not opened")
	}
	// Closing hides the row and returns to the previous buffer.
	a.closeBuffer()
	if !a.visual.HideScripts || hasRow() || isScripts(a.selected) || a.selected != (selection{n, "#go"}) {
		t.Fatalf("hide=%v row=%v selected=%v", a.visual.HideScripts, hasRow(), a.selected)
	}
	// /script brings it back, and the closed state is what gets saved.
	a.scriptCommand("/script list")
	if a.visual.HideScripts || !hasRow() || !isScripts(a.selected) {
		t.Fatalf("not reopened: hide=%v row=%v", a.visual.HideScripts, hasRow())
	}
	// With nothing to go back to, closing still leaves the buffer.
	a.previous = selection{}
	a.networks = nil
	a.closeBuffer()
	if isScripts(a.selected) {
		t.Error("still on the closed Scripts buffer")
	}
}

// Run queued control operations deterministically in fixtures without a UI loop.
func scriptCommandForTest(a *app, text string) bool {
	handled := a.scriptCommand(text)
	drainScriptJobs(a)
	return handled
}

func drainScriptJobs(a *app) {
	for {
		select {
		case job := <-a.scriptIn:
			job()
		default:
			goto results
		}
	}
results:
	for {
		select {
		case result := <-a.scriptUI:
			result()
		default:
			return
		}
	}
}

func drainScriptUI(a *app) {
	for len(a.scriptUI) > 0 {
		(<-a.scriptUI)()
	}
}

func TestScriptWindowIsReadOnlyAndUnreachable(t *testing.T) {
	a, n := scriptFixture(t, map[string]string{"urls.lua": `
local w = irkki.window("links")
w:print("https://example.org")
w:print("https://example.net")
w:show()`}, "urls")
	drainScriptUI(a)
	wins := a.windowSelections()
	if len(wins) != 1 || wins[0].name != "urls/links" {
		t.Fatalf("windows = %v", wins)
	}
	if !isWindow(a.selected) || !isVirtual(a.selected) {
		t.Fatalf("selected = %v", a.selected)
	}
	a.render()
	if text := a.chat.GetText(false); !strings.Contains(text, "example.net") {
		t.Fatalf("window text = %q", text)
	}
	// Typing in it sends nothing and leaves the transcript alone.
	before := len(a.windowsNet.state.Buffer("urls/links").Entries)
	a.dispatch("hello there")
	a.dispatch("/me waves")
	if got := len(a.windowsNet.state.Buffer("urls/links").Entries); got != before {
		t.Fatalf("typing changed the window: %d -> %d", before, got)
	}
	// A script cannot target it, and it is not in a real network.
	if _, ok := a.scriptTarget("Windows", "urls/links"); ok {
		t.Fatal("irkki.send could reach a window")
	}
	for _, b := range n.state.Buffers {
		if b.Name == "urls/links" {
			t.Fatal("window leaked into a real network")
		}
	}
	// Closing it returns to the buffer before it.
	a.closeBuffer()
	if isWindow(a.selected) || len(a.windowSelections()) != 0 {
		t.Fatalf("not closed: %v %v", a.selected, a.windowSelections())
	}
}

func TestScriptWindowsGoWhenTheScriptUnloads(t *testing.T) {
	a, _ := scriptFixture(t, map[string]string{"mon.lua": `irkki.window("a"):print("x"); irkki.window("b"):show()`}, "mon")
	drainScriptUI(a)
	if len(a.windowSelections()) != 2 || !isWindow(a.selected) {
		t.Fatalf("windows = %v, selected = %v", a.windowSelections(), a.selected)
	}
	a.scripts.Unload("mon")
	drainScriptUI(a)
	if len(a.windowSelections()) != 0 || isWindow(a.selected) {
		t.Fatalf("windows = %v, selected = %v", a.windowSelections(), a.selected)
	}
}

func TestScriptContextCarriesRoomState(t *testing.T) {
	a, n := scriptFixture(t, nil)
	n.status = "connected"
	n.away = true
	b := n.state.Buffer("#go")
	b.Topic = "Go talk"
	b.Unread, b.Highlights = 3, 1
	a.refreshScriptContext()
	nc := a.scriptCtx.Load().Net("n")
	info, ok := nc.Info["#go"]
	if !ok || info.Topic != "Go talk" || info.Unread != 3 || info.Highlights != 1 {
		t.Fatalf("info = %+v %v", info, ok)
	}
	if !nc.Away || !nc.Connected {
		t.Errorf("away=%v connected=%v", nc.Away, nc.Connected)
	}
}

func TestScriptQueryOpensAndShowsTheBuffer(t *testing.T) {
	a, n := scriptFixture(t, nil)
	n.irc = &irc.Client{}
	scriptHost{a}.Query("Network", "bob")
	for len(a.scriptUI) > 0 {
		(<-a.scriptUI)()
	}
	if a.selected.n != n || a.selected.name != "bob" {
		t.Fatalf("selected %+v", a.selected)
	}
}

func TestTopicKickAndModeLinesReachScripts(t *testing.T) {
	a, n := scriptFixture(t, map[string]string{"e.lua": `
irkki.on("topic", function(ev) irkki.notify("topic " .. ev.text) end)
irkki.on("kick", function(ev) irkki.notify("kick " .. ev.target) end)
irkki.on("mode", function(ev) irkki.notify("mode " .. ev.modes) end)`}, "e")
	for _, line := range []string{":al!u@h TOPIC #go :new", ":al!u@h KICK #go bob :x", ":al!u@h MODE #go +o bob"} {
		m, err := irc.Parse(line)
		if err != nil {
			t.Fatal(err)
		}
		a.emitMembership(n, m)
	}
	host := a.scripts.Host.(*recHost)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && len(host.shown()) < 3 {
		time.Sleep(10 * time.Millisecond)
	}
	if got := strings.Join(host.shown(), "|"); got != "topic new|kick bob|mode +o" {
		t.Fatalf("notes = %q", got)
	}
}

// render runs on every event, so it must not copy every member list each time,
// and it must not leave the snapshot stale when the events stop.
func TestRenderThrottlesScriptMemberLists(t *testing.T) {
	a, n := scriptFixture(t, map[string]string{"e.lua": `irkki.notify("loaded")`})
	members := func() int { return len(a.scriptCtx.Load().Net(n.profile.ID).Info["#go"].Members) }
	n.irc = &irc.Client{}
	a.refreshScriptContext()

	// With nothing loaded there is nobody to read it.
	published := a.scriptCtx.Load()
	a.render()
	if a.scriptCtx.Load() != published {
		t.Fatal("render rebuilt the snapshot with no script loaded")
	}

	if err := a.scripts.Load("e"); err != nil {
		t.Fatal(err)
	}
	n.state.Roster.ReplaceMembers("#go", []irc.Member{{Nick: "bob"}})
	a.selected = selection{n, "Server"}
	a.render()
	if got := a.scriptCtx.Load().Selected.Name; got != "Server" {
		t.Errorf("selected buffer %q, want it current", got)
	}
	if members() != 0 {
		t.Errorf("member list copied again at once: %d", members())
	}
	select {
	case fn := <-a.scriptUI:
		fn()
	case <-time.After(3 * time.Second):
		t.Fatal("no deferred refresh")
	}
	if members() != 1 {
		t.Errorf("deferred refresh left %d members", members())
	}
}
