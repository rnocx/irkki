package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/irc"
)

func tagmsg(t *testing.T, line string) irc.Message {
	t.Helper()
	m, err := irc.Parse(line)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestTypingShownInComposerBorder(t *testing.T) {
	a, n, _ := jumpFixture(t)
	a.visual.ShowTyping = true
	a.selected = selection{n, "#a"}

	a.ircMessage(n, tagmsg(t, "@+typing=active :Alice!a@h TAGMSG #a"))
	if got := typingBar(a); !strings.Contains(got, "Alice is typing") {
		t.Fatalf("title %q", got)
	}
	a.ircMessage(n, tagmsg(t, "@+typing=active :bob!b@h TAGMSG #a"))
	if got := typingBar(a); !strings.Contains(got, "Alice and bob are typing") {
		t.Fatalf("title %q", got)
	}
	// Someone typing in another buffer is not shown here.
	a.ircMessage(n, tagmsg(t, "@+typing=active :carol!c@h TAGMSG #b"))
	if got := typingBar(a); strings.Contains(got, "carol") {
		t.Fatalf("leaked another buffer: %q", got)
	}
	// Speaking clears that person.
	a.ircMessage(n, tagmsg(t, ":Alice!a@h PRIVMSG #a :hello"))
	if got := typingBar(a); !strings.Contains(got, "bob is typing") || strings.Contains(got, "Alice") {
		t.Fatalf("after speaking: %q", got)
	}
	a.ircMessage(n, tagmsg(t, "@+typing=done :bob!b@h TAGMSG #a"))
	if got := typingBar(a); got != "" {
		t.Fatalf("done should clear: %q", got)
	}
}

func TestTypingPrivateOwnNickAndQuit(t *testing.T) {
	a, n, _ := jumpFixture(t)
	a.visual.ShowTyping = true
	a.selected = selection{n, "dave"}
	n.state.Buffer("dave")

	a.ircMessage(n, tagmsg(t, "@+typing=active :dave!d@h TAGMSG me"))
	if got := typingBar(a); !strings.Contains(got, "dave is typing") {
		t.Fatalf("private chat: %q", got)
	}
	a.ircMessage(n, tagmsg(t, ":dave!d@h QUIT :bye"))
	if got := typingBar(a); got != "" {
		t.Fatalf("quit should clear: %q", got)
	}
	// Our own typing, echoed back by a bouncer, is never shown.
	a.selected = selection{n, "#a"}
	a.ircMessage(n, tagmsg(t, "@+typing=active :me!m@h TAGMSG #a"))
	if got := typingBar(a); got != "" {
		t.Fatalf("own nick: %q", got)
	}
}

func TestTypingHiddenWhenDisabledAndNeverAChatLine(t *testing.T) {
	a, n, _ := jumpFixture(t)
	a.visual.ShowTyping = false
	a.selected = selection{n, "#a"}
	before := len(n.state.Buffer("#a").Entries)
	a.ircMessage(n, tagmsg(t, "@+typing=active :alice!a@h TAGMSG #a"))
	if got := typingBar(a); got != "" {
		t.Fatalf("shown while disabled: %q", got)
	}
	if len(n.state.Buffer("#a").Entries) != before {
		t.Fatal("typing became a chat line")
	}
}

func TestTypingCommandAndDefaults(t *testing.T) {
	a, n, _ := jumpFixture(t)
	a.selected = selection{n, "#a"}
	if a.visual.SendTyping {
		t.Fatal("sending must be off by default")
	}
	if got := a.typingBuffer(); got != "" {
		t.Fatalf("no target while sending is off: %q", got)
	}
	a.send("/typing send on")
	if !a.visual.SendTyping || !strings.Contains(a.status.GetText(true), "sending on") {
		t.Fatalf("send on: %v %q", a.visual.SendTyping, a.status.GetText(true))
	}
	a.send("/typing show off")
	if a.visual.ShowTyping {
		t.Fatal("show off")
	}
	a.send("/typing show")
	if !a.visual.ShowTyping {
		t.Fatal("show toggles")
	}
	a.send("/typing")
	if !strings.Contains(a.status.GetText(true), "showing on, sending on") {
		t.Fatal(a.status.GetText(true))
	}
	a.send("/typing bogus")
	if !strings.Contains(a.status.GetText(true), "Usage") {
		t.Fatal(a.status.GetText(true))
	}
}

func TestTypingLineIsDrawnOnScreen(t *testing.T) {
	a, n, _ := jumpFixture(t)
	a.visual.ShowTyping = true
	rows := screenRows(t, a, func() {
		a.selectBuffer(selection{n, "#a"})
		a.ircMessage(n, tagmsg(t, "@+typing=active :alice!a@h TAGMSG #a"))
	})
	for _, row := range rows {
		if strings.Contains(row, "alice is typing") {
			return
		}
	}
	t.Fatalf("typing line not on screen:\n%s", strings.Join(rows, "\n"))
}

func TestCapCommandListsCapabilities(t *testing.T) {
	a, n, _ := jumpFixture(t)
	a.selected = selection{n, "#a"}
	n.irc = &irc.Client{}
	a.send("/cap")
	lines := n.state.Buffer("#a").Entries
	if len(lines) == 0 || !strings.Contains(lines[len(lines)-1].Text, "IRCv3 capabilities:") {
		t.Fatalf("no /cap output: %v", lines)
	}
	a.send("/cap offered")
	lines = n.state.Buffer("#a").Entries
	if !strings.Contains(lines[len(lines)-1].Text, "Server-advertised") {
		t.Fatal(lines[len(lines)-1].Text)
	}
	a.send("/cap bogus")
	if !strings.Contains(a.status.GetText(true), "Usage") {
		t.Fatal(a.status.GetText(true))
	}
}

// A closed buffer named like our own nick (or "*") must not hide server output.
func TestServerLinesSurviveClosedOwnNickBuffer(t *testing.T) {
	a, n, _ := jumpFixture(t)
	a.selected = selection{n, "Server"}
	n.closed = n.closed.Close(n.state.Roster, "me").Close(n.state.Roster, "*")
	a.ircMessage(n, tagmsg(t, ":irc.example 372 me :- Message of the day"))
	a.ircMessage(n, tagmsg(t, ":irc.example NOTICE * :*** Looking up your hostname"))
	var got []string
	for _, e := range n.state.Buffer("Server").Entries {
		got = append(got, e.Text)
	}
	if !strings.Contains(strings.Join(got, "\n"), "Message of the day") {
		t.Fatalf("MOTD was dropped: %v", got)
	}
}

// typingBar is what the typing indicator is showing ("" when it isn't).
func typingBar(a *app) string {
	if a.typingShown {
		return a.status.GetText(true)
	}
	return ""
}

func TestTypingBorrowsStatusBarAndGivesItBack(t *testing.T) {
	a, n, _ := jumpFixture(t)
	a.visual.ShowTyping = true
	a.selected = selection{n, "#a"}
	a.message("Connected to Libera")
	a.ircMessage(n, tagmsg(t, "@+typing=active :alice!a@h TAGMSG #a"))
	if got := a.status.GetText(true); got != "Connected to Libera" {
		t.Fatalf("a fresh message must not be hidden: %q", got)
	}
	a.statusAt = a.statusAt.Add(-10 * time.Second)
	a.refreshTyping()
	if got := a.status.GetText(true); !strings.Contains(got, "alice is typing") {
		t.Fatalf("after the hold the indicator shows: %q", got)
	}
	a.ircMessage(n, tagmsg(t, "@+typing=done :alice!a@h TAGMSG #a"))
	if got := a.status.GetText(true); got != "Connected to Libera" {
		t.Fatalf("the previous text should come back: %q", got)
	}
	a.statusAt = a.statusAt.Add(-10 * time.Second)
	a.ircMessage(n, tagmsg(t, "@+typing=active :alice!a@h TAGMSG #a"))
	a.message("Not connected")
	if got := a.status.GetText(true); got != "Not connected" {
		t.Fatalf("a message wins over the indicator: %q", got)
	}
}
