package ui

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2/test"
)

func typingView(t *testing.T) *view {
	t.Helper()
	a := test.NewApp()
	t.Cleanup(a.Quit)
	v := newView(a)
	t.Cleanup(v.w.Close)
	v.nick = "me"
	v.ready = true
	for _, line := range []string{":me!u@h JOIN #go * :Me", ":alice!a@host JOIN #go * :Alice", ":bob!b@host JOIN #go * :Bob"} {
		serverLine(t, v, line)
	}
	v.jumpBuffer("#go")
	return v
}

func TestTypingShownUnderComposer(t *testing.T) {
	v := typingView(t)
	if v.typingHint.Text != defaultHint {
		t.Fatalf("hint %q", v.typingHint.Text)
	}
	before := len(v.history["#go"])
	serverLine(t, v, "@+typing=active :alice!a@host TAGMSG #go")
	if !strings.Contains(v.typingHint.Text, "alice is typing") {
		t.Fatalf("hint %q", v.typingHint.Text)
	}
	serverLine(t, v, "@+typing=active :bob!b@host TAGMSG #go")
	if !strings.Contains(v.typingHint.Text, "alice and bob are typing") {
		t.Fatalf("hint %q", v.typingHint.Text)
	}
	if len(v.history["#go"]) != before {
		t.Fatal("typing became a chat line")
	}
	serverLine(t, v, ":alice!a@host PRIVMSG #go :hi")
	if !strings.Contains(v.typingHint.Text, "bob is typing") {
		t.Fatalf("speaking should clear alice: %q", v.typingHint.Text)
	}
	serverLine(t, v, "@+typing=done :bob!b@host TAGMSG #go")
	if v.typingHint.Text != defaultHint {
		t.Fatalf("done should restore the hint: %q", v.typingHint.Text)
	}
	serverLine(t, v, "@+typing=active :me!u@h TAGMSG #go")
	if v.typingHint.Text != defaultHint {
		t.Fatalf("own typing shown: %q", v.typingHint.Text)
	}
}

func TestTypingPrivateChatAndOtherBuffers(t *testing.T) {
	v := typingView(t)
	v.ensureBuffer("alice", false)
	serverLine(t, v, "@+typing=active :alice!a@host TAGMSG me")
	if strings.Contains(v.typingHint.Text, "alice") {
		t.Fatalf("a private chat's typing leaked into #go: %q", v.typingHint.Text)
	}
	v.jumpBuffer("alice")
	v.refreshTyping()
	if !strings.Contains(v.typingHint.Text, "alice is typing") {
		t.Fatalf("hint %q", v.typingHint.Text)
	}
	serverLine(t, v, ":alice!a@host QUIT :bye")
	if v.typingHint.Text != defaultHint {
		t.Fatalf("quit should clear: %q", v.typingHint.Text)
	}
}

func TestTypingSettingsAndCommand(t *testing.T) {
	v := typingView(t)
	if v.sendTyping() {
		t.Fatal("sending must be off by default")
	}
	if !v.showTyping() {
		t.Fatal("showing should be on by default")
	}
	v.typingCommand("#go", "send on")
	if !v.sendTyping() {
		t.Fatal("send on")
	}
	v.typingCommand("#go", "show off")
	serverLine(t, v, "@+typing=active :alice!a@host TAGMSG #go")
	if v.typingHint.Text != defaultHint {
		t.Fatalf("shown while disabled: %q", v.typingHint.Text)
	}
	v.typingCommand("#go", "show")
	if !v.showTyping() {
		t.Fatal("bare toggle")
	}
	v.typingCommand("#go", "send")
	if v.sendTyping() {
		t.Fatal("send toggles off")
	}
	if got := v.typingBuffer(); got != "" {
		t.Fatalf("no target with no client: %q", got)
	}
}
