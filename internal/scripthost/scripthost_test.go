package scripthost

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/script"
)

func TestParseCommand(t *testing.T) {
	cases := []struct {
		in   string
		want Command
		ok   bool
	}{
		{"/script", Command{Open: true}, true},
		{"/SCRIPT list", Command{Open: true}, true},
		{"/script load a", Command{Verb: "load", Name: "a"}, true},
		{"/script RELOAD", Command{Verb: "reload"}, true},
		{"/script reload a", Command{Verb: "reload", Name: "a"}, true},
		{"/script available", Command{Open: true, Verb: "available"}, true},
		{"/script install urls", Command{Verb: "install", Name: "urls"}, true},
		{"/script update urls", Command{Verb: "update", Name: "urls"}, true},
		{"/script upgrade", Command{Verb: "upgrade"}, true},
		{"/script upgrade x", Command{Bad: true}, true},
		{"/script install", Command{Bad: true}, true},
		{"/script available x", Command{Bad: true}, true},
		{"/script load", Command{Bad: true}, true},
		{"/script list a", Command{Bad: true}, true},
		{"/script load a b", Command{Bad: true}, true},
		{"/script frob a", Command{Bad: true}, true},
		{"/scripts load a", Command{}, false},
		{"/join #go", Command{}, false},
		{"script load a", Command{}, false},
		{"", Command{}, false},
	}
	for _, c := range cases {
		got, ok := ParseCommand(c.in)
		if ok != c.ok || got != c.want {
			t.Errorf("ParseCommand(%q) = %+v, %v; want %+v, %v", c.in, got, ok, c.want, c.ok)
		}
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
		got, ok := InputResult(c.v)
		if got != c.want || ok != c.ok {
			t.Errorf("%+v = %q,%v want %q,%v", c.v, got, ok, c.want, c.ok)
		}
	}
}

func TestWantsInput(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "i.lua"), []byte(`irkki.on("input", function() end)`), 0o600); err != nil {
		t.Fatal(err)
	}
	m := script.NewManager(dir, nil)
	defer m.Close()
	if WantsInput(m, "hello") {
		t.Error("offered with no handler loaded")
	}
	if err := m.Load("i"); err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]bool{
		"hello": true, "//literal": true, "/me waves": false, "/": false,
		"": false, "  ": false, "two\nlines": false, "a\rb": false,
	} {
		if got := WantsInput(m, text); got != want {
			t.Errorf("WantsInput(%q) = %v, want %v", text, got, want)
		}
	}
	if WantsInput(nil, "hello") {
		t.Error("offered with no manager")
	}
}

func TestStateLabels(t *testing.T) {
	cases := []struct {
		row  Row
		want string
	}{
		{Row{}, "off"},
		{Row{Loaded: true}, "loaded"},
		{Row{NeedsOK: true}, "needs ok"},
		{Row{NeedsOK: true, Loaded: true}, "loaded"},
		{Row{Err: "x"}, "error"},
		{Row{Loaded: true, Failed: true, Err: "x"}, "stopped"},
	}
	for _, c := range cases {
		if got := State(c.row); got != c.want {
			t.Errorf("State(%+v) = %q, want %q", c.row, got, c.want)
		}
	}
}

func TestMembershipFields(t *testing.T) {
	parse := func(s string) irc.Message {
		m, err := irc.Parse(s)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	event, f, ok := MembershipFields("Net", parse(":bob!u@h PART #go :bye"))
	if !ok || event != "part" || f["buffer"] != "#go" || f["nick"] != "bob" || f["reason"] != "bye" || f["network"] != "Net" {
		t.Errorf("part: %v %v %v", event, f, ok)
	}
	if event, f, ok = MembershipFields("Net", parse(":bob!u@h QUIT")); !ok || event != "quit" || f["reason"] != "" {
		t.Errorf("quit without a reason: %v %v %v", event, f, ok)
	}
	if event, _, ok = MembershipFields("Net", parse(":bob!u@h JOIN #go")); !ok || event != "join" {
		t.Errorf("join: %v %v", event, ok)
	}
	for _, line := range []string{":bob!u@h PRIVMSG #go :hi", ":bob!u@h NICK x"} {
		if _, _, ok := MembershipFields("Net", parse(line)); ok {
			t.Errorf("%q is not membership", line)
		}
	}
	if _, _, ok := MembershipFields("Net", irc.Message{Command: "JOIN"}); ok {
		t.Error("a JOIN with no channel must be ignored, not crash")
	}
}

func TestCleanStripsEscapesAndControls(t *testing.T) {
	if got := Clean("a\x1b[31mred\x1b[0m\tb\x00c\x7fd\n"); got != "ared bcd" {
		t.Errorf("Clean = %q", got)
	}
}

func TestApprovalTextShowsEverythingAndFlagsLocalHosts(t *testing.T) {
	text := ApprovalText(script.Header{Name: "weather", Version: "1.0", Author: "me", Description: "shows\x1b[31m weather",
		Permissions: []string{script.PermLog, script.PermNet}, Hosts: []string{"api.example.com", "localhost"}})
	for _, want := range []string{"weather 1.0 by me", "shows weather", "log: write files under logs/weather/", "api.example.com", "send as you"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
	if strings.Contains(text, "\x1b") {
		t.Error("escape sequence reached the prompt")
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "localhost") != strings.Contains(line, "your own machine") {
			t.Errorf("local host flag wrong on %q", line)
		}
	}
}

func TestRunRejectsAnUnknownOperation(t *testing.T) {
	m := script.NewManager(t.TempDir(), nil)
	defer m.Close()
	if _, err := Run(m, "frob", "a"); err == nil {
		t.Error("unknown operation accepted")
	}
	if _, err := Run(m, "load", "missing"); err == nil {
		t.Error("loading a missing script succeeded")
	}
	if _, err := Run(m, "reload", ""); err != nil {
		t.Errorf("reload with nothing loaded: %v", err)
	}
}

func TestHelpDetailAndNamesForScriptCommands(t *testing.T) {
	dir := t.TempDir()
	body := `irkki.command("/away", {usage = "[why]", summary = "set an away reply"}, function() end)`
	if err := os.WriteFile(filepath.Join(dir, "away.lua"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	m := script.NewManager(dir, nil)
	defer m.Close()
	if Help(m) != "" || len(CommandNames(m)) != 0 {
		t.Error("help or names before anything is loaded")
	}
	if err := m.Load("away"); err != nil {
		t.Fatal(err)
	}
	if h := Help(m); !strings.Contains(h, "/away [why]: set an away reply (away)") {
		t.Errorf("help = %q", h)
	}
	if d, ok := CommandDetail(m, "away"); !ok || !strings.Contains(d, "set an away reply") {
		t.Errorf("detail = %q %v", d, ok)
	}
	if _, ok := CommandDetail(m, "/nope"); ok {
		t.Error("detail for an unknown command")
	}
	if n := CommandNames(m); len(n) != 1 || n[0] != "/away" {
		t.Errorf("names = %v", n)
	}
	if Help(nil) != "" || CommandNames(nil) != nil {
		t.Error("nil manager must give nothing")
	}
}

func TestEncryptionApprovalExplainsTrustAndPlaintextControls(t *testing.T) {
	text := ApprovalText(script.Header{Name: "otr", Permissions: []string{script.PermEncryption}})
	for _, word := range []string{"OTR", "fingerprints", "plaintext"} {
		if !strings.Contains(text, word) {
			t.Fatalf("approval omits %s: %s", word, text)
		}
	}
}

func TestCodeLinesAreSafeToDraw(t *testing.T) {
	got := CodeLines("a\tb\r\n\x1b[31mred\x1b[0m\n‮evil‬ \u009b x​y\n")
	want := []string{"a    b", "red", "<U+202E>evil<U+202C>  x<U+200B>y"}
	if len(got) != len(want) {
		t.Fatalf("lines: %q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d: got %q, want %q", i, got[i], want[i])
		}
	}
	long := CodeLines(strings.Repeat("x", 5000))
	if n := len([]rune(long[0])); n != codeLineMax+1 {
		t.Errorf("a long line was %d runes", n)
	}
}

func TestParseCommandAcceptsView(t *testing.T) {
	if c, ok := ParseCommand("/script view demo"); !ok || c.Bad || c.Verb != "view" || c.Name != "demo" {
		t.Fatalf("view: %+v", c)
	}
	if c, _ := ParseCommand("/script view"); !c.Bad {
		t.Fatal("view without a name should show the usage")
	}
}

func TestTopicKickAndModeFields(t *testing.T) {
	parse := func(s string) irc.Message {
		m, err := irc.Parse(s)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	event, f, ok := MembershipFields("Net", parse(":al!u@h TOPIC #go :new topic"))
	if !ok || event != "topic" || f["buffer"] != "#go" || f["nick"] != "al" || f["text"] != "new topic" {
		t.Errorf("topic: %v %v %v", event, f, ok)
	}
	if _, f, ok = MembershipFields("Net", parse(":al!u@h TOPIC #go")); !ok || f["text"] != "" {
		t.Errorf("cleared topic: %v %v", f, ok)
	}
	event, f, ok = MembershipFields("Net", parse(":al!u@h KICK #go bob :spam"))
	if !ok || event != "kick" || f["nick"] != "al" || f["target"] != "bob" || f["reason"] != "spam" || f["buffer"] != "#go" {
		t.Errorf("kick: %v %v %v", event, f, ok)
	}
	if _, f, ok = MembershipFields("Net", parse(":al!u@h KICK #go bob")); !ok || f["reason"] != "" {
		t.Errorf("kick without a reason: %v %v", f, ok)
	}
	event, f, ok = MembershipFields("Net", parse(":al!u@h MODE #go +ov bob carol"))
	if !ok || event != "mode" || f["modes"] != "+ov" || f["args"] != "bob carol" || f["nick"] != "al" {
		t.Errorf("mode: %v %v %v", event, f, ok)
	}
	if _, _, ok = MembershipFields("Net", parse(":me MODE me +i")); ok {
		t.Error("a user mode is not a channel mode event")
	}
	for _, m := range []irc.Message{{Command: "KICK", Params: []string{"#go"}}, {Command: "MODE", Params: []string{"", "+i"}}, {Command: "TOPIC"}} {
		if _, _, ok := MembershipFields("Net", m); ok {
			t.Errorf("%v must be ignored, not crash", m)
		}
	}
}
