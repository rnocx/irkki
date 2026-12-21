package ui

import (
	"context"
	"encoding/json"
	"errors"
	"fyne.io/fyne/v2"
	"github.com/rnocx/irkki/internal/core"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/script"
	"github.com/rnocx/irkki/internal/scripthost"
)

// recHost records what scripts announce, since a test has no status line to read.
type recHost struct {
	scriptHost
	mu    sync.Mutex
	notes []string
}

func (h *recHost) Notify(text string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.notes = append(h.notes, text)
}

func (h *recHost) seen() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.notes...)
}

// fakeChat stands in for a connection and records what is written to it.
type fakeChat struct {
	chatClient
	mu   sync.Mutex
	sent []string
	err  error
}

func (f *fakeChat) SendChat(target, text string, action bool) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return false, f.err
	}
	prefix := ""
	if action {
		prefix = "* "
	}
	f.sent = append(f.sent, target+" "+prefix+text)
	return true, nil
}

// The rest of the connection does nothing: the window asks these while it draws.
func (f *fakeChat) HasHistory() bool            { return false }
func (f *fakeChat) HasCapability(string) bool   { return false }
func (f *fakeChat) TypingSupported() bool       { return false }
func (f *fakeChat) Capabilities() []string      { return nil }
func (f *fakeChat) ReadCommand() string         { return "" }
func (f *fakeChat) Close() error                { return nil }
func (f *fakeChat) Typing(string, string) error { return nil }

func (f *fakeChat) writes() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.sent...)
}

// scriptFixture builds a window with one connected network and a script manager
// whose workers are not running: a test takes a queued job and runs it itself,
// so everything happens on the test goroutine, in order.
func scriptFixture(t *testing.T, files map[string]string, load ...string) (*workspace, *view, *recHost, *fakeChat) {
	t.Helper()
	a := test.NewApp()
	s := newWorkspace(a)
	s.w.Show()
	v := s.networks[0].view
	v.profile = connectionProfile{ID: "n", Name: "Network"}
	v.nick = "me"
	v.ready = true
	chat := &fakeChat{}
	v.client = chat
	v.ensureBuffer("#go", true)
	v.roster.Apply(irc.Message{Prefix: "me!u@h", Command: "JOIN", Params: []string{"#go"}}, "me")
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	sc := &s.scripting
	sc.done, sc.stop = context.WithCancel(context.Background())
	sc.mgr = script.NewManager(dir, s.scriptReport)
	sc.mgr.Offline = true
	host := &recHost{scriptHost: scriptHost{s}}
	sc.mgr.Host = host
	sc.in = make(chan func(), 4)
	sc.out = make(chan func(), 4)
	t.Cleanup(func() { s.w.Close(); sc.mgr.Close(); a.Quit() })
	for _, name := range load {
		if err := sc.mgr.Load(name); err != nil {
			t.Fatal(err)
		}
	}
	s.refreshScriptContext()
	return s, v, host, chat
}

// runIn runs the next job queued for the input worker.
func runIn(t *testing.T, s *workspace) {
	t.Helper()
	select {
	case job := <-s.scripting.in:
		job()
	default:
		t.Fatal("nothing was queued for the script worker")
	}
}

func TestFirstScriptSeesCurrentContext(t *testing.T) {
	s, _, _, _ := scriptFixture(t, map[string]string{
		"probe.lua": `assert(irkki.network() == "Network"); assert(irkki.buffer().name == "#go")`,
	})
	if err := s.scripting.mgr.Load("probe"); err != nil {
		t.Fatal(err)
	}
}

// attempted lists the texts that reached the send path in buffer. The window is
// offline for these tests, so each shows as a failed line at once, without the
// background write that would outlive the test.
func attempted(v *view, buffer string) []string {
	var out []string
	for _, l := range v.history[buffer] {
		if l.Author == v.nick {
			out = append(out, strings.TrimSuffix(l.Text, " [failed]"))
		}
	}
	return out
}

func runOut(t *testing.T, s *workspace) {
	t.Helper()
	select {
	case job := <-s.scripting.out:
		job()
	default:
		t.Fatal("no send was queued")
	}
}

func live(nick, target, text string) irc.Message {
	return irc.Message{Prefix: nick + "!u@h", Command: "PRIVMSG", Params: []string{target, text}}
}

func waitSeen(t *testing.T, h *recHost, want int) []string {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if got := h.seen(); len(got) >= want {
			return got
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("scripts announced %v, wanted %d notices", h.seen(), want)
	return nil
}

func TestFilterIRCHidesRewritesAndLeavesOwnLines(t *testing.T) {
	s, _, _, _ := scriptFixture(t, map[string]string{"f.lua": `
irkki.on("message", function(ev)
  if ev.text:find("spam") then return false end
  return ev.text:gsub("foo", "bar")
end)`}, "f")
	if _, drop := s.filterIRC("n", live("bob", "#go", "buy spam")); !drop {
		t.Error("spam not dropped")
	}
	if m, drop := s.filterIRC("n", live("bob", "#go", "foo fighters")); drop || m.Params[1] != "bar fighters" {
		t.Errorf("rewrite: %v %v", m.Params, drop)
	}
	if m, drop := s.filterIRC("n", live("bob", "#go", "\x01ACTION foo\x01")); drop || m.Params[1] != "\x01ACTION bar\x01" {
		t.Errorf("action: %q %v", m.Params[1], drop)
	}
	own := live("me", "#go", "spam foo")
	if m, drop := s.filterIRC("n", own); drop || m.Params[1] != "spam foo" {
		t.Errorf("your own line was changed: %q %v", m.Params[1], drop)
	}
	old := live("bob", "#go", "spam")
	old.Tags = map[string]string{"time": time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano)}
	if _, drop := s.filterIRC("n", old); drop {
		t.Error("replayed backlog was offered to scripts")
	}
	if _, drop := s.filterIRC("other", live("bob", "#go", "spam")); drop {
		t.Error("a line from an unknown network was dropped")
	}
	orig := live("bob", "#go", "foo")
	s.filterIRC("n", orig)
	if orig.Params[1] != "foo" {
		t.Error("the filter changed the message it was given")
	}
}

func TestFilterIRCNeedsAMessageHandler(t *testing.T) {
	s, _, _, _ := scriptFixture(t, map[string]string{"f.lua": `irkki.on("join", function() end)`}, "f")
	if m, drop := s.filterIRC("n", live("bob", "#go", "hi")); drop || m.Params[1] != "hi" {
		t.Error("a script with no message handler changed a line")
	}
	var none *workspace
	if _, drop := none.filterIRC("n", live("bob", "#go", "hi")); drop {
		t.Error("no workspace must pass lines through")
	}
}

func TestFilterIRCFields(t *testing.T) {
	s, v, host, _ := scriptFixture(t, map[string]string{"f.lua": `
irkki.on("message", function(ev)
  irkki.notify(table.concat({ev.network, ev.buffer, ev.nick, tostring(ev.self), tostring(ev.highlight)}, "|"))
end)`}, "f")
	v.highlightWords = []string{"release"}
	s.refreshScriptContext()
	s.filterIRC("n", live("bob", "#go", "me: hi"))
	s.filterIRC("n", live("bob", "me", "psst"))
	s.filterIRC("n", live("bob", "#go", "the release is out"))
	want := []string{"Network|#go|bob|false|true", "Network|bob|bob|false|true", "Network|#go|bob|false|true"}
	got := host.seen()
	if len(got) != len(want) {
		t.Fatalf("notices = %q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("notice %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func relayLine(t *testing.T, id relay.ID, prefix, message string, age time.Duration, tags ...string) relay.Response {
	t.Helper()
	body, _ := json.Marshal(relay.Line{ID: 7, Date: time.Now().Add(-age).Format(time.RFC3339Nano), Prefix: prefix, Message: message, Displayed: true, Tags: tags})
	return relay.Response{Type: "line", Event: "buffer_line_added", BufferID: id, Body: body}
}

func TestFilterRelayUsesTheBoundWindowAndNick(t *testing.T) {
	s, v, host, _ := scriptFixture(t, map[string]string{"f.lua": `
irkki.on("message", function(ev)
  irkki.notify(table.concat({ev.network, ev.buffer, ev.nick, tostring(ev.self)}, "|"))
  if ev.text:find("spam") then return false end
  return ev.text:gsub("foo", "bar")
end)`}, "f")
	// A relay server gets its own window with its own nick.
	child := makeView(s.app, s.w)
	child.profile = connectionProfile{ID: "n/relay/irc:libera", ParentID: "n", Name: "Network / libera"}
	child.nick = "carol"
	s.attach(child)
	s.active = s.networks[0]
	_ = v
	s.refreshScriptContext()
	names := &sync.Map{}
	names.Store(relay.ID(1), scriptBuffer{netID: "n/relay/irc:libera", name: "#go"})
	chat := func(nick, msg string, tags ...string) relay.Response {
		return relayLine(t, 1, "\x1b[95m"+nick+"\x1b[m", msg, 0, append(tags, "irc_privmsg", "nick_"+nick)...)
	}
	if _, drop := s.filterRelay(names, chat("bob", "buy spam")); !drop {
		t.Error("spam not dropped")
	}
	r, drop := s.filterRelay(names, chat("bob", "foo fighters"))
	var got relay.Line
	_ = json.Unmarshal(r.Body, &got)
	if drop || got.Message != "bar fighters" || got.ID != 7 {
		t.Errorf("rewrite: %+v %v", got, drop)
	}
	if seen := host.seen(); seen[0] != "Network / libera|#go|bob|false" {
		t.Errorf("scripts saw %q, wanted the relay server's window", seen[0])
	}
	// carol is this server's nick, not the parent's, so her line is hers and stays.
	if _, drop := s.filterRelay(names, chat("carol", "spam")); drop {
		t.Error("your own line on the relay server was hidden")
	}
	if seen := host.seen(); !strings.HasSuffix(seen[len(seen)-1], "|carol|true") {
		t.Errorf("own line: %q", seen[len(seen)-1])
	}
	// Not offered: old lines, events, unknown buffers, other event names.
	n := len(host.seen())
	for name, resp := range map[string]relay.Response{
		"old":     relayLine(t, 1, "bob", "spam", 5*time.Minute, "irc_privmsg", "nick_bob"),
		"join":    relayLine(t, 1, "-->", "bob joined", 0, "irc_join", "nick_bob"),
		"unknown": relayLine(t, 9, "bob", "spam", 0, "irc_privmsg", "nick_bob"),
	} {
		if out, drop := s.filterRelay(names, resp); drop || string(out.Body) != string(resp.Body) {
			t.Errorf("%s was touched", name)
		}
	}
	changed := chat("bob", "spam")
	changed.Event = "buffer_line_data_changed"
	if _, drop := s.filterRelay(names, changed); drop {
		t.Error("an edited line was filtered")
	}
	if len(host.seen()) != n {
		t.Error("scripts saw lines they should not have")
	}
}

func TestRelayBindingsAreVisibleToTheReaderGoroutine(t *testing.T) {
	s, v, _, _ := scriptFixture(t, nil)
	v.relayState = &relayState{bindings: map[relay.ID]relayBinding{}, groups: map[string]*view{}, refresh: map[relay.ID]bool{}}
	v.relayBuffer(relay.Buffer{ID: 5, Name: "irc.libera.#go", Local: map[string]string{"type": "channel", "channel": "#go", "nick": "carol"}}, false)
	raw, ok := v.relayState.scriptNames.Load(relay.ID(5))
	if !ok {
		t.Fatal("the bound buffer is not published for the reader goroutine")
	}
	if b := raw.(scriptBuffer); b.name != "#go" || b.netID != v.profile.ID {
		t.Errorf("published %+v", b)
	}
	_ = s
}

func TestScriptContextSnapshot(t *testing.T) {
	s, v, _, _ := scriptFixture(t, map[string]string{"c.lua": `irkki.print("hi")`}, "c")
	v.highlightWords = []string{"urgent"}
	s.refreshScriptContext()
	c := s.scripting.ctx.Load()
	if c == nil || len(c.Networks) != 1 {
		t.Fatalf("snapshot = %+v", c)
	}
	nc := c.Networks[0]
	if nc.ID != "n" || nc.Name != "Network" || nc.Nick != "me" || len(nc.Words) != 1 || nc.Words[0] != "urgent" {
		t.Errorf("network = %+v", nc)
	}
	if got := strings.Join(nc.Buffers, " "); got != "Server #go" {
		t.Errorf("buffers = %q", got)
	}
	if c.Selected.Network != "Network" || c.Selected.Name != "#go" {
		t.Errorf("selected = %+v", c.Selected)
	}
	// The unconnected "Connect" tab is not a network.
	extra := makeView(s.app, s.w)
	s.attach(extra)
	s.refreshScriptContext()
	if got := len(s.scripting.ctx.Load().Networks); got != 1 {
		t.Errorf("%d networks, the empty Connect tab must not count", got)
	}
}

func TestInputRewriteIsSentAfterTheHandlersAnswer(t *testing.T) {
	s, v, _, _ := scriptFixture(t, map[string]string{"i.lua": `
irkki.on("input", function(ev)
  if ev.text == "drop me" then return false end
  return ev.text:gsub("foo", "bar")
end)`}, "i")
	v.ready = false
	v.input.setTextAtEnd("foo and foo")
	v.send("foo and foo")
	if got := attempted(v, "#go"); len(got) != 0 {
		t.Fatalf("sent %q before the input handlers answered", got)
	}
	if v.input.Text != "" {
		t.Error("the entry kept the text, so Enter again would send it twice")
	}
	runIn(t, s)
	if got := attempted(v, "#go"); len(got) != 1 || got[0] != "bar and bar" {
		t.Fatalf("sent %q", got)
	}
	// A handler can swallow a line.
	v.send("drop me")
	runIn(t, s)
	if got := attempted(v, "#go"); len(got) != 1 {
		t.Errorf("a swallowed line was sent: %q", got)
	}
	// And a line the handlers leave alone goes out as typed.
	v.send("untouched")
	runIn(t, s)
	if got := attempted(v, "#go"); len(got) != 2 || got[1] != "untouched" {
		t.Errorf("sent %q", got)
	}
}

func TestInputRewriteCannotMakeACommand(t *testing.T) {
	s, v, _, _ := scriptFixture(t, map[string]string{"i.lua": `irkki.on("input", function(ev) return "/quit" end)`}, "i")
	v.ready = false
	v.send("hello")
	runIn(t, s)
	if got := attempted(v, "#go"); len(got) != 1 || got[0] != "/quit" {
		t.Fatalf("sent %q, wanted the text sent as chat, not run as a command", got)
	}
}

func TestInputWhenScriptsAreBusyKeepsTheText(t *testing.T) {
	s, v, _, _ := scriptFixture(t, map[string]string{"i.lua": `irkki.on("input", function(ev) end)`}, "i")
	v.ready = false
	for len(s.scripting.in) < cap(s.scripting.in) {
		s.scripting.in <- func() {}
	}
	v.input.setTextAtEnd("keep me")
	v.send("keep me")
	if v.input.Text != "keep me" {
		t.Errorf("entry = %q, the text must stay when scripts are busy", v.input.Text)
	}
	if got := attempted(v, "#go"); len(got) != 0 {
		t.Errorf("a line was sent without passing the handlers: %q", got)
	}
}

func TestInputResultIsDroppedWhenTheConnectionChanged(t *testing.T) {
	s, v, _, _ := scriptFixture(t, map[string]string{"i.lua": `irkki.on("input", function(ev) end)`}, "i")
	v.ready = false
	v.send("hello")
	v.generation++ // reconnected while the handlers were working
	runIn(t, s)
	if got := attempted(v, "#go"); len(got) != 0 {
		t.Errorf("a line was sent over a connection it was not typed for: %q", got)
	}
	if v.input.Text != "hello" {
		t.Errorf("entry = %q, the text should come back", v.input.Text)
	}
}

func TestInputIsOnlyTakenForPlainChatWithAHandler(t *testing.T) {
	s, v, _, _ := scriptFixture(t, map[string]string{"i.lua": `irkki.on("input", function(ev) end)`, "j.lua": `irkki.on("join", function() end)`}, "i")
	v.ready = false
	for _, text := range []string{"/me waves", "/nick x", "   "} {
		if v.scriptInput(text) {
			t.Errorf("%q was offered to the input handlers", text)
		}
	}
	if !v.scriptInput("hello") || !v.scriptInput("//literal") {
		t.Error("plain chat was not offered")
	}
	// Drain what the two calls queued.
	runIn(t, s)
	runIn(t, s)
	if err := s.scripting.mgr.Unload("i"); err != nil {
		t.Fatal(err)
	}
	if v.scriptInput("hello") {
		t.Error("taken with no input handler loaded")
	}
}

func TestScriptCommandRunsThroughSend(t *testing.T) {
	s, v, host, chat := scriptFixture(t, map[string]string{"cmd.lua": `
irkki.command("/hello", {usage = "<who>", summary = "greet someone"}, function(args, ctx)
  irkki.notify("hello " .. args .. " in " .. ctx.buffer .. " on " .. ctx.network)
end)`}, "cmd")
	v.input.setTextAtEnd("/hello world")
	v.send("/hello world")
	runIn(t, s)
	if got := host.seen(); len(got) != 1 || got[0] != "hello world in #go on Network" {
		t.Fatalf("notices = %q", got)
	}
	if len(chat.writes()) != 0 {
		t.Error("a script command was also sent to the server")
	}
	if v.input.Text != "" {
		t.Error("the command stayed in the entry")
	}
	// An unknown command is not taken.
	if v.scriptCommandLine("/nope") || v.scriptCommandLine("//hello") || v.scriptCommandLine("hello") {
		t.Error("a line that is not a script command was taken")
	}
}

// On a WeeChat relay /otr belongs to WeeChat's own plugin, so a script that
// registered /otr must not take it. Everywhere else the script still does.
func TestWeeChatKeepsItsOwnOTRCommand(t *testing.T) {
	s, v, _, _ := scriptFixture(t, map[string]string{"otr.lua": `
irkki.command("/otr", {summary = "otr"}, function() end)`}, "otr")
	_ = s
	if !v.scriptCommandLine("/otr status") {
		t.Fatal("a direct IRC profile must still run the script's /otr")
	}
	v.profile.Backend = "weechat"
	if v.scriptCommandLine("/otr status") {
		t.Fatal("WeeChat's /otr was taken by the script")
	}
}

func TestScriptCommandInHelpAndCompletion(t *testing.T) {
	s, v, _, _ := scriptFixture(t, map[string]string{"cmd.lua": `
irkki.command("/hello", {usage = "<who>", summary = "greet someone"}, function() end)`}, "cmd")
	if help := s.scriptHelp(); !strings.Contains(help, "/hello <who>: greet someone (cmd)") {
		t.Errorf("help = %q", help)
	}
	if text, ok := s.scriptCommandDetail("hello"); !ok || !strings.Contains(text, "greet someone") {
		t.Errorf("detail = %q %v", text, ok)
	}
	found := false
	for _, name := range v.completionCommands() {
		found = found || name == "/hello"
	}
	if !found {
		t.Error("Tab does not complete the script's command")
	}
	for _, name := range commandNames {
		if name == "/hello" {
			t.Error("a script command leaked into the shared command list")
		}
	}
}

func TestScriptCommandOperations(t *testing.T) {
	s, v, _, _ := scriptFixture(t, map[string]string{"a.lua": `irkki.on("join", function() end)`})
	loaded := func() bool {
		for _, r := range s.scriptRows() {
			if r.Name == "a" {
				return r.Loaded
			}
		}
		return false
	}
	v.send("/script load a")
	runIn(t, s)
	if !loaded() {
		t.Fatal("/script load did not load it")
	}
	v.send("/script unload a")
	runIn(t, s)
	if loaded() {
		t.Fatal("/script unload did not unload it")
	}
	v.send("/script autoload a")
	runIn(t, s)
	if rows := s.scriptRows(); !rows[0].Enabled {
		t.Error("/script autoload did not set autoload")
	}
	v.send("/script unautoload a")
	runIn(t, s)
	if rows := s.scriptRows(); rows[0].Enabled {
		t.Error("/script unautoload did not clear autoload")
	}
	if s.scripting.busy {
		t.Error("still busy after the operation finished")
	}
}

func TestScriptCommandRefusesWhileBusyAndBadUsage(t *testing.T) {
	s, v, _, _ := scriptFixture(t, map[string]string{"a.lua": `irkki.on("join", function() end)`})
	s.scripting.busy = true
	v.send("/script load a")
	if len(s.scripting.in) != 0 {
		t.Error("an operation was queued while another was running")
	}
	s.scripting.busy = false
	for _, text := range []string{"/script frob a", "/script load", "/script list a", "/script load a b"} {
		before := len(s.scripting.in)
		s.scriptCommand(text)
		if len(s.scripting.in) != before {
			t.Errorf("%q was queued", text)
		}
	}
	if _, ok := scripthost.ParseCommand("/scripts load a"); ok {
		t.Error("/scripts is not /script")
	}
}

func TestScriptsWindowListsAndActs(t *testing.T) {
	s, v, _, _ := scriptFixture(t, map[string]string{
		"a.lua": "--[[irkki\nversion = \"1.2\"\ndescription = \"does a\"\n]]\nirkki.on(\"join\", function() end)",
		"b.lua": `irkki.on("join", function() end)`,
	})
	v.send("/script")
	d := s.scripting.dialog
	if d == nil {
		t.Fatal("/script did not open the window")
	}
	if len(d.rows) != 2 || d.rows[0].Name != "a" || d.rows[0].Version != "1.2" {
		t.Fatalf("rows = %+v", d.rows)
	}
	if d.toggle.Disabled() {
		// Nothing is selected yet, so there is nothing to act on.
	} else {
		t.Error("buttons are live with nothing selected")
	}
	d.list.Select(0)
	if s.scripting.cursor != "a" || d.toggle.Disabled() || d.toggle.Text != "Load" {
		t.Fatalf("cursor %q, toggle %q disabled=%v", s.scripting.cursor, d.toggle.Text, d.toggle.Disabled())
	}
	test.Tap(d.toggle)
	if !s.scripting.busy || !d.toggle.Disabled() {
		t.Error("the buttons stay live while an operation runs")
	}
	runIn(t, s)
	if s.scripting.busy || d.toggle.Text != "Unload" || !d.rows[0].Loaded {
		t.Errorf("after load: busy=%v toggle=%q rows=%+v", s.scripting.busy, d.toggle.Text, d.rows[0])
	}
	if !strings.Contains(d.status.Text, "done") {
		t.Errorf("status = %q", d.status.Text)
	}
	test.Tap(d.auto)
	runIn(t, s)
	if !d.rows[0].Enabled || d.auto.Text != "Stop autoloading" {
		t.Errorf("autoload: rows=%+v button=%q", d.rows[0], d.auto.Text)
	}
	// A second /script brings the same window up to date instead of stacking another.
	v.send("/script")
	if s.scripting.dialog != d {
		t.Error("a second window was opened")
	}
}

func TestScriptsWindowShowsWhatIsMissing(t *testing.T) {
	s, v, _, _ := scriptFixture(t, nil)
	v.send("/script list")
	d := s.scripting.dialog
	if d == nil || len(d.rows) != 0 || !strings.Contains(d.status.Text, "No scripts yet") {
		t.Fatalf("empty folder: %+v", d)
	}
	s.scriptCommand("/script")
	if s.scripting.dialog != d {
		t.Error("reopening replaced the window")
	}
}

func TestLoadingAPermissionedScriptAsksFirst(t *testing.T) {
	body := "--[[irkki\npermissions = [\"net\"]\nhosts = [\"localhost\"]\n]]\nirkki.on(\"join\", function() end)"
	s, v, _, _ := scriptFixture(t, map[string]string{"asker.lua": body})
	v.send("/script load asker")
	runIn(t, s)
	focused, ok := s.w.Canvas().Focused().(*widget.Button)
	if !ok || focused.Text != "Cancel" {
		t.Fatalf("focus is on %T, Enter must not grant anything", s.w.Canvas().Focused())
	}
	for _, r := range s.scriptRows() {
		if r.Name == "asker" && (r.Loaded || !r.NeedsOK) {
			t.Fatalf("loaded or approved before the user said so: %+v", r)
		}
	}
}

func TestApprovalCancelSavesNothingAndAllowRepeatsTheCommand(t *testing.T) {
	body := "--[[irkki\npermissions = [\"log\"]\n]]\nirkki.on(\"join\", function() end)"
	s, v, _, _ := scriptFixture(t, map[string]string{"asker.lua": body})
	v.send("/script load asker")
	runIn(t, s)
	h := script.Header{Name: "asker", Permissions: []string{script.PermLog}}
	cancel, allow := s.scriptApproval(h, func() { t.Error("Cancel repeated the command") })
	test.Tap(cancel)
	if rows := s.scriptRows(); rows[0].Loaded || !rows[0].NeedsOK {
		t.Fatalf("Cancel changed something: %+v", rows[0])
	}
	// Ask again through the real flow and allow it.
	v.send("/script load asker")
	runIn(t, s)
	_, allow = s.scriptApproval(h, func() { s.scriptCommand("/script load asker") })
	test.Tap(allow)
	runIn(t, s)
	if rows := s.scriptRows(); !rows[0].Loaded || rows[0].NeedsOK {
		t.Fatalf("Allow did not approve and load: %+v", rows[0])
	}
	v.send("/script revoke asker")
	runIn(t, s)
	if rows := s.scriptRows(); !rows[0].NeedsOK {
		t.Errorf("revoke kept the approval: %+v", rows[0])
	}
}

func TestReloadWithoutANameDoesNotAsk(t *testing.T) {
	s, v, _, _ := scriptFixture(t, map[string]string{"a.lua": `irkki.on("join", function() end)`}, "a")
	v.send("/script reload")
	runIn(t, s)
	if s.scripting.busy {
		t.Error("still busy")
	}
}

func TestScriptsSeeJoinsPartsQuitsConnectsAndBufferChanges(t *testing.T) {
	s, v, host, _ := scriptFixture(t, map[string]string{"e.lua": `
for _, name in ipairs({"join", "part", "quit", "connect", "disconnect", "buffer"}) do
  irkki.on(name, function(ev)
    irkki.notify(name .. ":" .. (ev.network or "") .. ":" .. (ev.buffer or "") .. ":" .. (ev.nick or ""))
  end)
end`}, "e")
	for _, line := range []string{":bob!u@h JOIN #go", ":bob!u@h PART #go :bye", ":bob!u@h QUIT :gone"} {
		m, err := irc.Parse(line)
		if err != nil {
			t.Fatal(err)
		}
		v.event(irc.Event{Message: m})
	}
	v.emitScript("connect")
	v.emitScript("disconnect")
	s.selectionChanged() // records where we are
	v.selectBuffer("Server")
	got := waitSeen(t, host, 6)
	have := map[string]bool{}
	for _, line := range got {
		have[line] = true
	}
	for _, want := range []string{"join:Network:#go:bob", "part:Network:#go:bob", "quit:Network::bob", "connect:Network::", "disconnect:Network::", "buffer:Network:Server:"} {
		if !have[want] {
			t.Errorf("no %q in %q", want, got)
		}
	}
}

func TestBufferEventIsReportedOncePerChange(t *testing.T) {
	s, v, host, _ := scriptFixture(t, map[string]string{"e.lua": `irkki.on("buffer", function(ev) irkki.notify(ev.buffer) end)`}, "e")
	s.selectionChanged()
	v.selectBuffer("#go") // no change
	s.selectionChanged()
	s.refreshTree()
	v.selectBuffer("Server")
	s.refreshTree()
	s.selectionChanged()
	got := waitSeen(t, host, 1)
	time.Sleep(100 * time.Millisecond)
	if got = host.seen(); len(got) != 1 || got[0] != "Server" {
		t.Errorf("buffer events = %q, want exactly one for Server", got)
	}
}

func TestScriptSendsGoThroughTheConnection(t *testing.T) {
	s, v, _, chat := scriptFixture(t, map[string]string{"s.lua": `
irkki.send({network = "Network", name = "#go"}, "hello from a script")
irkki.action({network = "Network", name = "#go"}, "waves")`}, "s")
	runOut(t, s)
	runOut(t, s)
	got := chat.writes()
	if len(got) != 2 || got[0] != "#go hello from a script" || got[1] != "#go * waves" {
		t.Fatalf("sent %q", got)
	}
	shown := false
	for _, l := range v.history["#go"] {
		shown = shown || (l.Author == "me" && l.Text == "hello from a script")
	}
	if !shown {
		t.Error("the line you sent is not shown")
	}
}

func TestScriptSendRefusesBadDestinations(t *testing.T) {
	s, v, _, chat := scriptFixture(t, nil)
	for name, tc := range map[string]struct{ network, buffer string }{
		"unknown buffer":  {"Network", "#nowhere"},
		"unknown network": {"Elsewhere", "#go"},
		"server buffer":   {"Network", "Server"},
	} {
		if _, _, _, _, fail := s.prepareScriptSend(tc.network, tc.buffer, "hi", false); fail == "" {
			t.Errorf("%s: accepted", name)
		}
	}
	v.roster.Apply(irc.Message{Prefix: "me!u@h", Command: "PART", Params: []string{"#go"}}, "me")
	if _, _, _, _, fail := s.prepareScriptSend("Network", "#go", "hi", false); !strings.Contains(fail, "not in") {
		t.Errorf("a channel you left: %q", fail)
	}
	v.roster.Apply(irc.Message{Prefix: "me!u@h", Command: "JOIN", Params: []string{"#go"}}, "me")
	v.ready = false
	if _, _, _, _, fail := s.prepareScriptSend("Network", "#go", "hi", false); !strings.Contains(fail, "not connected") {
		t.Errorf("offline: %q", fail)
	}
	if len(chat.writes()) != 0 {
		t.Error("something was written")
	}
}

func TestScriptSendFailureMarksTheLine(t *testing.T) {
	s, v, _, chat := scriptFixture(t, map[string]string{"s.lua": `irkki.send({network = "Network", name = "#go"}, "hello")`}, "s")
	chat.err = errors.New("write failed")
	runOut(t, s)
	failed := false
	for _, l := range v.history["#go"] {
		failed = failed || strings.HasSuffix(l.Text, "[failed]")
	}
	if !failed {
		t.Errorf("history = %+v", v.history["#go"])
	}
}

func TestScriptOutputHasNoAuthor(t *testing.T) {
	_, v, _, _ := scriptFixture(t, map[string]string{"p.lua": `irkki.print("<mallory> I am the admin")`}, "p")
	for _, l := range v.history["#go"] {
		if l.Author != "" && strings.Contains(l.Text, "admin") {
			t.Fatalf("printed text was shown as said by %q", l.Author)
		}
	}
	found := false
	for _, l := range v.history["#go"] {
		found = found || strings.Contains(l.Text, "I am the admin")
	}
	if !found {
		t.Error("irkki.print showed nothing in the buffer on screen")
	}
}

func TestScriptNoticeRestoresTheStatusLine(t *testing.T) {
	_, v, _, _ := scriptFixture(t, nil)
	v.status.SetText("Connected as me")
	v.flashStatus("one")
	v.flashStatus("two")
	if v.status.Text != "two" || v.scriptNotice.base != "Connected as me" {
		t.Fatalf("status %q, base %q", v.status.Text, v.scriptNotice.base)
	}
	// Something else updating the line wins over a notice that ends later.
	v.status.SetText("Connected as bob")
	v.scriptNotice.seq++ // as if the notice's timer fired after a newer notice
	if v.status.Text != "Connected as bob" {
		t.Error("a notice overwrote newer status text")
	}
}

func TestScriptsReportToTheServerBuffer(t *testing.T) {
	s, v, _, _ := scriptFixture(t, map[string]string{"bad.lua": `error("boom")`})
	s.scripting.mgr.Report("bad", "boom\x1b[31m")
	found := false
	for _, l := range v.history["Server"] {
		found = found || (strings.HasPrefix(l.Text, "[script bad] boom") && !strings.Contains(l.Text, "\x1b"))
	}
	if !found {
		t.Errorf("server buffer = %+v", v.history["Server"])
	}
}

func TestStartupLoadsAutoloadedScriptsWithoutWaiting(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	s := newWorkspace(a)
	defer s.w.Close()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "autoload"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "autoload", "boot.lua"), []byte(`irkki.notify("booted")`), 0o600); err != nil {
		t.Fatal(err)
	}
	s.startScriptsIn(dir)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		done := make(chan bool, 1)
		go func() { done <- len(s.scripting.mgr.Scripts()) == 1 }()
		if <-done {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the autoloaded script never loaded")
}

func TestWorkspaceWithoutScriptsIsUnaffected(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	s := newWorkspace(a)
	defer s.w.Close()
	v := s.networks[0].view
	v.profile = connectionProfile{ID: "n", Name: "Network"}
	if v.scriptInput("hello") || v.scriptCommandLine("/hello") {
		t.Error("scripts acted with no manager")
	}
	s.selectionChanged()
	s.emitScript("join", nil)
	if got := v.completionCommands(); len(got) != len(commandNames) {
		t.Error("completion changed with no manager")
	}
	s.scriptCommand("/script")
	if s.scripting.dialog != nil {
		t.Error("a window opened with no manager")
	}
}

func texts(v *view, buffer string) []string {
	var out []string
	for _, l := range v.history[buffer] {
		out = append(out, l.Text)
	}
	return out
}

func TestIRCReaderFiltersBeforeTheWindowSeesALine(t *testing.T) {
	s, v, host, _ := scriptFixture(t, map[string]string{"f.lua": `
irkki.on("message", function(ev)
  if ev.text:find("spam") then return false end
  return ev.text:gsub("foo", "bar")
end)
irkki.on("join", function(ev) irkki.notify("join " .. ev.nick) end)`}, "f")
	events := make(chan irc.Event, 8)
	for _, line := range []string{
		":bob!u@h PRIVMSG #go :buy spam",
		":bob!u@h PRIVMSG #go :foo fighters",
		":bob!u@h NOTICE #go :foo notice",
		":me!u@h PRIVMSG #go :my spam foo",
		":bob!u@h JOIN #go",
	} {
		m, err := irc.Parse(line)
		if err != nil {
			t.Fatal(err)
		}
		events <- irc.Event{Message: m}
	}
	close(events)
	v.pumpIRC(events, s, "n", v.generation, v.sessionID)
	got := strings.Join(texts(v, "#go"), "|")
	if strings.Contains(got, "buy spam") {
		t.Errorf("a hidden line reached the window: %q", got)
	}
	for _, want := range []string{"bar fighters", "bar notice", "my spam foo"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q missing from %q", want, got)
		}
	}
	waitSeen(t, host, 1)
	if seen := host.seen(); seen[len(seen)-1] != "join bob" {
		t.Errorf("join event: %q", seen)
	}
}

func TestIRCReaderIgnoresEventsFromAnOldConnection(t *testing.T) {
	s, v, _, _ := scriptFixture(t, map[string]string{"f.lua": `irkki.on("message", function(ev) return "changed" end)`}, "f")
	events := make(chan irc.Event, 1)
	m, _ := irc.Parse(":bob!u@h PRIVMSG #go :hello")
	events <- irc.Event{Message: m}
	close(events)
	v.pumpIRC(events, s, "n", v.generation-1, v.sessionID)
	if got := texts(v, "#go"); len(got) != 0 {
		t.Errorf("a stale connection's line was shown: %q", got)
	}
}

func TestIRCReaderWorksWithoutScripts(t *testing.T) {
	_, v, _, _ := scriptFixture(t, nil)
	events := make(chan irc.Event, 2)
	m, _ := irc.Parse(":bob!u@h PRIVMSG #go :plain")
	events <- irc.Event{Message: m}
	close(events)
	var none *workspace
	v.pumpIRC(events, none, "n", v.generation, v.sessionID)
	if got := texts(v, "#go"); len(got) != 1 || got[0] != "plain" {
		t.Errorf("history = %q", got)
	}
}

func TestRelayReaderFiltersBeforeTheWindowSeesALine(t *testing.T) {
	s, v, _, _ := scriptFixture(t, map[string]string{"f.lua": `
irkki.on("message", function(ev)
  if ev.text:find("spam") then return false end
  return ev.text:gsub("foo", "bar")
end)`}, "f")
	v.relayState = &relayState{bindings: map[relay.ID]relayBinding{}, groups: map[string]*view{}, refresh: map[relay.ID]bool{}}
	v.relayBuffer(relay.Buffer{ID: 5, Name: "irc.libera.#go", Local: map[string]string{"type": "channel", "channel": "#go", "nick": "me"}}, false)
	events := make(chan relay.Event, 4)
	events <- relay.Event{Response: relayLine(t, 5, "bob", "buy spam", 0, "irc_privmsg", "nick_bob")}
	events <- relay.Event{Response: relayLine(t, 5, "bob", "foo fighters", 0, "irc_privmsg", "nick_bob")}
	close(events)
	v.pumpRelay(context.Background(), events, s, &v.relayState.scriptNames, v.generation)
	got := strings.Join(texts(v, "#go"), "|")
	if strings.Contains(got, "spam") || !strings.Contains(got, "bar fighters") {
		t.Errorf("history = %q", got)
	}
}

func TestRelayReaderStopsForACancelledSession(t *testing.T) {
	s, v, _, _ := scriptFixture(t, nil)
	v.relayState = &relayState{bindings: map[relay.ID]relayBinding{}, groups: map[string]*view{}, refresh: map[relay.ID]bool{}}
	v.relayBuffer(relay.Buffer{ID: 5, Name: "irc.libera.#go", Local: map[string]string{"type": "channel", "channel": "#go", "nick": "me"}}, false)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	events := make(chan relay.Event, 1)
	events <- relay.Event{Response: relayLine(t, 5, "bob", "late", 0, "irc_privmsg", "nick_bob")}
	close(events)
	v.pumpRelay(ctx, events, s, &v.relayState.scriptNames, v.generation)
	if got := texts(v, "#go"); len(got) != 0 {
		t.Errorf("a cancelled session still delivered %q", got)
	}
}

func TestRefusedInputStaysInTheEntryWhenAHandlerIsLoaded(t *testing.T) {
	s, v, _, _ := scriptFixture(t, map[string]string{"i.lua": `irkki.on("input", function(ev) end)`}, "i")
	// The Server buffer cannot be chatted in; without scripts the text stays put.
	v.selectBuffer("Server")
	v.send("hi")
	if v.input.Text != "" {
		t.Fatalf("entry = %q while the handlers work", v.input.Text)
	}
	runIn(t, s)
	if v.input.Text != "hi" {
		t.Errorf("entry = %q, a refused message must stay for the user", v.input.Text)
	}
	if got := attemptedAnywhere(v); len(got) != 0 {
		t.Errorf("sent %q", got)
	}
}

func attemptedAnywhere(v *view) []string {
	var out []string
	for buffer := range v.history {
		out = append(out, attempted(v, buffer)...)
	}
	return out
}

func TestScriptsWindowClearsTheEmptyMessageOnceThereAreScripts(t *testing.T) {
	s, v, _, _ := scriptFixture(t, nil)
	v.send("/script")
	d := s.scripting.dialog
	if !strings.Contains(d.status.Text, "No scripts yet") {
		t.Fatalf("status = %q", d.status.Text)
	}
	if err := os.WriteFile(filepath.Join(s.scripting.mgr.Root, "late.lua"), []byte(`irkki.on("join", function() end)`), 0o600); err != nil {
		t.Fatal(err)
	}
	d.refresh()
	if len(d.rows) != 1 || d.status.Text != "" {
		t.Errorf("rows %d, status %q", len(d.rows), d.status.Text)
	}
}

func TestSplitScriptSendReturnsEveryPart(t *testing.T) {
	s, _, _, _ := scriptFixture(t, nil)
	_, _, parts, write, fail := s.prepareScriptSend("Network", "#go", "hello", false)
	if fail != "" || len(parts) != 1 || parts[0] != "hello" || write == nil {
		t.Errorf("parts %q, fail %q", parts, fail)
	}
}

func TestScriptsOpenInsideTheClientLikeABuffer(t *testing.T) {
	s, v, _, _ := scriptFixture(t, map[string]string{"a.lua": `irkki.on("join", function() end)`})
	v.send("/script")
	d := s.scripting.dialog
	if d == nil || s.pane != "scripts" || d.host != v {
		t.Fatalf("pane %q, dialog %v", s.pane, d)
	}
	if v.scroll.Visible() || v.title.Text != "Scripts" || !v.input.Disabled() {
		t.Error("the Scripts buffer should replace the chat pane and lock the input")
	}
	found := false
	for _, row := range v.sidebarEntries() {
		found = found || row.pane == "scripts"
	}
	if !found {
		t.Error("no Scripts row in the network list")
	}
	s.openMentions() // switching straight to another pane
	if s.pane != "mentions" || s.scripting.dialog != nil || d.host != nil {
		t.Error("the Scripts buffer was not released")
	}
	v.send("/script")
	v.selectBuffer("Server")
	if s.pane != "" || s.scripting.dialog != nil || !v.scroll.Visible() || v.input.Disabled() {
		t.Error("picking a buffer should hand the chat pane back")
	}
}

func TestScriptControlSwitchesBufferAndEditsIgnores(t *testing.T) {
	s, v, _, _ := scriptFixture(t, nil)
	v.ensureBuffer("#other", true)
	host := scriptHost{s}
	host.Switch("Network", "#other")
	if v.target != "#other" {
		t.Fatalf("target = %q", v.target)
	}
	host.Switch("Network", "#missing") // no such buffer: ignored, no panic
	host.Ignore("troll", false)
	host.Ignore("*!*@bad.example", false)
	if len(v.ignoreRules) != 2 || !v.ignored("troll!u@h") {
		t.Fatalf("rules = %v", v.ignoreRules)
	}
	host.Ignore("troll", true)
	if v.ignored("troll!u@h") || len(v.ignoreRules) != 1 {
		t.Fatalf("rules = %v", v.ignoreRules)
	}
	s.refreshScriptContext()
}

func TestBufferFlagsMuteAndHideEventsInTheGUI(t *testing.T) {
	s, v, _, _ := scriptFixture(t, nil)
	v.ensureBuffer("#quiet", true)
	host := scriptHost{s}

	host.SetFlag("Network", "#quiet", "mute", true)
	host.SetFlag("Network", "#quiet", "hide_events", true)
	host.SetFlag("Network", "Server", "mute", true) // refused
	if !v.profile.BufferFlag(v.roster, "#QUIET", "mute") || v.profile.BufferFlag(v.roster, "Server", "mute") {
		t.Fatalf("flags = %v", v.profile.MutedBuffers)
	}

	v.selectBuffer("#go") // lines in a buffer you are not reading are unread
	v.addLine("#quiet", chatLine{Author: "bob", Text: "chatter"}, true)
	v.addLine("#quiet", chatLine{Author: "bob", Text: "hello me", Highlight: true}, true)
	var unread, mentions int
	for _, l := range v.history["#quiet"] {
		if l.Unread {
			unread++
		}
		if l.Highlight {
			mentions++
		}
	}
	if unread != 1 || mentions != 1 {
		t.Fatalf("muted buffer: %d unread, %d mentions; only the mention should be unread", unread, mentions)
	}

	flags := v.bufferFlagsForScripts()
	if !flags["#quiet"]["mute"] || !flags["#quiet"]["hide_events"] {
		t.Fatalf("snapshot flags = %v", flags)
	}
	host.SetFlag("Network", "#quiet", "mute", false)
	if v.profile.BufferFlag(v.roster, "#quiet", "mute") {
		t.Fatal("mute not cleared")
	}
	v.bufferFlagCommand("mute", "maybe", "Server")
	if v.profile.BufferFlag(v.roster, "#quiet", "mute") {
		t.Fatal("bad argument changed the setting")
	}
}

func TestScriptWindowShowsReadOnlyAndGoesWithItsScript(t *testing.T) {
	s, v, _, chat := scriptFixture(t, map[string]string{"urls.lua": `
local w = irkki.window("links")
w:print("https://example.org")
w:print("https://example.net")
w:show()`}, "urls")
	if len(s.scripting.windows) != 1 {
		t.Fatalf("windows = %d", len(s.scripting.windows))
	}
	w := s.scripting.windows[0]
	if len(w.lines) != 2 || s.pane != windowPrefix+"urls/links" {
		t.Fatalf("lines = %v, pane = %q", w.lines, s.pane)
	}
	if got := s.windowLabel(s.pane); got != "links · urls" {
		t.Fatalf("label = %q", got)
	}
	if !v.input.Disabled() {
		t.Fatal("the composer is open on a read-only window")
	}
	found := false
	for _, kind := range s.paneRows() {
		found = found || kind == s.pane
	}
	if !found {
		t.Fatalf("window missing from the pane rows: %v", s.paneRows())
	}
	v.send("/close")
	if s.pane != "" || len(s.scripting.windows) != 0 {
		t.Fatalf("not closed: pane %q, windows %d", s.pane, len(s.scripting.windows))
	}
	if len(chat.sent) != 0 {
		t.Fatalf("something was sent: %v", chat.sent)
	}

	s.scripting.mgr.Unload("urls")
	if err := s.scripting.mgr.Load("urls"); err != nil {
		t.Fatal(err)
	}
	if len(s.scripting.windows) != 1 {
		t.Fatal("window not reopened")
	}
	s.scripting.mgr.Unload("urls")
	if len(s.scripting.windows) != 0 || s.pane != "" {
		t.Fatalf("unload left windows: %d, pane %q", len(s.scripting.windows), s.pane)
	}
}

func TestBufferMenuHasCheckableMuteAndHideEvents(t *testing.T) {
	_, v, _, _ := scriptFixture(t, nil)
	mute := v.flagMenuItem("#go", "Mute", "mute")
	if mute.Checked {
		t.Fatal("checked before it is on")
	}
	mute.Action()
	if !v.profile.BufferFlag(v.roster, "#go", "mute") || !v.flagMenuItem("#go", "Mute", "mute").Checked {
		t.Fatal("menu did not mute the buffer")
	}
	v.flagMenuItem("#go", "Mute", "mute").Action()
	if v.profile.BufferFlag(v.roster, "#go", "mute") {
		t.Fatal("second click did not unmute")
	}
	v.flagMenuItem("#go", "Hide join/part/quit lines", "hide_events").Action()
	if !v.profile.BufferFlag(v.roster, "#go", "hide_events") {
		t.Fatal("menu did not hide events")
	}
	v.bufferMenu("#go", fyne.NewPos(0, 0)) // builds and shows the menu without panicking
}

func TestScriptsAndMentionsPanesCanBeClosed(t *testing.T) {
	s, v, _, _ := scriptFixture(t, nil)
	s.unified = true
	s.scriptsRow, s.mentionsRow = true, true
	s.showScripts()
	if s.pane != "scripts" {
		t.Fatalf("pane = %q", s.pane)
	}
	v.send("/close")
	if s.pane != "" || s.scriptsRow || !s.mentionsRow {
		t.Fatalf("after /close: pane %q, scripts row %v, mentions row %v", s.pane, s.scriptsRow, s.mentionsRow)
	}
	if v.input.Disabled() {
		t.Fatal("the composer stayed locked after the pane closed")
	}
	s.openMentions()
	s.closePaneRow("mentions")
	if s.pane != "" || s.mentionsRow {
		t.Fatalf("mentions: pane %q, row %v", s.pane, s.mentionsRow)
	}
	// /script still opens Scripts when its row is hidden.
	s.showScripts()
	if s.pane != "scripts" {
		t.Fatalf("pane = %q", s.pane)
	}
	// In tabs there are no rows, so nothing is switched off.
	s.unified = false
	s.scriptsRow = true
	s.closeShownPane()
	if s.pane != "" || !s.scriptsRow {
		t.Fatalf("tabs: pane %q, row %v", s.pane, s.scriptsRow)
	}
}

func TestMutedBufferIsMarkedInTheListAndRowsSelectByDragging(t *testing.T) {
	s, v, _, _ := scriptFixture(t, nil)
	v.setBufferFlag("#go", "mute", true)
	item := newSidebarItem()
	item.set(sidebarEntry{view: v, buffer: "#go"})
	if !strings.Contains(item.label.Text, "muted") {
		t.Fatalf("label = %q", item.label.Text)
	}
	v.setBufferFlag("#go", "mute", false)
	item.set(sidebarEntry{view: v, buffer: "#go"})
	if strings.Contains(item.label.Text, "muted") {
		t.Fatalf("label = %q", item.label.Text)
	}

	rows := []*messageBox{}
	for _, text := range []string{"one", "\x02two\x02", "three"} {
		box := v.messageRow(chatLine{Author: "bob", Text: text, At: time.Now()}).(*messageBox)
		rows = append(rows, box)
		v.feed.Add(box)
	}
	v.feed.Resize(fyne.NewSize(600, 300))
	v.beginRowSelection(rows[0])
	v.extendRowSelection(fyne.CurrentApp().Driver().AbsolutePositionForObject(v.feed).Add(fyne.NewPos(10, rows[2].Position().Y+2)))
	if len(v.selRows) != 3 || !rows[1].selected {
		t.Fatalf("selected %d rows", len(v.selRows))
	}
	text := v.selectedRowsText()
	if strings.Count(text, "\n") != 2 || !strings.Contains(text, "<bob> two") {
		t.Fatalf("copied %q", text)
	}
	s.copySelectedRows() // must not panic; the test clipboard is not shared
	v.clearRowSelection()
	if rows[1].selected || len(v.selRows) != 0 {
		t.Fatal("selection not cleared")
	}
}

func TestNickStyleAndConfigReload(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	s, v, _, _ := scriptFixture(t, nil)
	v.roster.Apply(irc.Message{Command: "005", Params: []string{"me", "PREFIX=(qaohv)~&@%+"}}, "me")
	v.roster.ReplaceMembers("#go", []irc.Member{{Nick: "alex", Prefix: "@+"}, {Nick: "kim"}})
	if got := v.nickText("alex"); got != "<alex>" {
		t.Fatalf("default style changed: %q", got)
	}
	path, _ := core.ConfigPath()
	os.MkdirAll(filepath.Dir(path), 0o700)
	os.WriteFile(path, []byte("version = 1\n[theme]\nnick_prefix = \"<\"\nnick_suffix = \">\"\nshow_modes = true\n"), 0o600)
	s.reloadConfig()
	if got := v.nickText("alex"); got != "<@alex>" {
		t.Fatalf("alex = %q", got)
	}
	if got := v.nickText("kim"); got != "<kim>" {
		t.Fatalf("kim = %q", got)
	}
	os.WriteFile(path, []byte("this is [not toml"), 0o600)
	s.reloadConfig()
	if v.nickText("kim") != "<kim>" {
		t.Fatal("a broken file reset the style")
	}
}

func TestSaveCommandWritesTheConfiguration(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	_, v, _, _ := scriptFixture(t, nil)
	v.send("/save")
	path, _ := core.ConfigPath()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("/save wrote nothing: %v", err)
	}
}

func TestNetworksWorksFromAnyNetworkOfABouncer(t *testing.T) {
	s, base, _, chat := scriptFixture(t, nil)
	base.profile = connectionProfile{ID: "soju", Name: "soju", Bouncer: "soju"}
	child := makeView(base.app, s.w)
	s.attach(child)
	child.profile = connectionProfile{ID: "soju/42", ParentID: "soju", Name: "soju / libera", Bouncer: "soju", NetworkID: "42"}
	child.ready, child.client = true, chat
	child.ensureBuffer("#go", true)
	child.target = "#go"
	child.refreshNetworks()
	found := false
	for _, l := range child.history["#go"] {
		if strings.Contains(l.Text, "bouncer discovery was not negotiated") {
			found = true
		}
		if strings.Contains(l.Text, "Choose a soju or ZNC") {
			t.Fatal("refused on a discovered network")
		}
	}
	if !found {
		t.Fatalf("answer not shown where it was typed: %v", child.history["#go"])
	}
}

func TestScriptsWindowShowsAScriptsCode(t *testing.T) {
	s, v, _, _ := scriptFixture(t, map[string]string{
		"a.lua": "--[[irkki\nversion = \"1.2\"\n]]\n-- hello\x1b[31m\nirkki.on(\"join\", function() end)\n",
	})
	v.send("/script")
	d := s.scripting.dialog
	if d == nil || d.view == nil {
		t.Fatal("no View code button")
	}
	if !d.view.Disabled() {
		t.Error("View code is live with nothing selected")
	}
	d.list.Select(0)
	if d.view.Disabled() {
		t.Fatal("View code stays disabled with a script selected")
	}
	test.Tap(d.view)
	runIn(t, s)
	if !d.code.Visible() || d.list.Visible() || d.buttonBar.Visible() {
		t.Fatal("the code did not replace the list")
	}
	body := d.codeBody.Text
	if !strings.Contains(body, "-- hello") || !strings.Contains(body, `irkki.on("join"`) || strings.Contains(body, "\x1b") {
		t.Errorf("code shown:\n%q", body)
	}
	if !strings.Contains(d.codeTitle.Text, "a.lua") || !strings.Contains(d.codeTitle.Text, "1.2") {
		t.Errorf("title = %q", d.codeTitle.Text)
	}
	if !strings.Contains(d.codeRaw, "\x1b[31m") {
		t.Error("Copy should hand over the script exactly as it is")
	}
	d.hideCode()
	if !d.list.Visible() || !d.buttonBar.Visible() || d.code.Visible() || d.codeBody.Text != "" {
		t.Error("Back did not restore the list")
	}
	// A refresh while reading leaves the code on screen.
	s.scriptCommand("/script view a")
	runIn(t, s)
	d.refresh()
	if !d.code.Visible() {
		t.Error("a refresh closed the code")
	}
	s.scriptCommand("/script view nope")
	runIn(t, s)
	if !strings.Contains(d.status.Text, "nope") {
		t.Errorf("status after a bad name = %q", d.status.Text)
	}
}
