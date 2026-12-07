package tui

import (
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/irc"
)

// A bouncer relays what the user's other clients send as messages from the
// user's own nick. They must show up here like any other line.
func TestMessagesFromOtherClientsOfTheSameUserAreShown(t *testing.T) {
	a, n := workflowFixture(t)
	n.pending = nil
	chat := func(buffer string) string {
		var out []string
		for _, e := range n.state.Buffer(buffer).Entries {
			out = append(out, e.Text)
		}
		return strings.Join(out, "|")
	}
	a.ircMessage(n, irc.Message{Prefix: "me!u@h", Command: "PRIVMSG", Params: []string{"#go", "from my phone"}, Tags: map[string]string{"msgid": "a1", "time": "2026-11-16T10:00:00.000Z"}})
	a.ircMessage(n, irc.Message{Prefix: "me!u@h", Command: "PRIVMSG", Params: []string{"bob", "dm from phone"}, Tags: map[string]string{"msgid": "a2"}})
	a.ircMessage(n, irc.Message{Prefix: "me!u@h", Command: "PRIVMSG", Params: []string{"#go", "\x01ACTION waves\x01"}, Tags: map[string]string{"msgid": "a3"}})
	if got := chat("#go"); !strings.Contains(got, "from my phone") || !strings.Contains(got, "waves") {
		t.Errorf("channel lines = %q", got)
	}
	if got := chat("bob"); !strings.Contains(got, "dm from phone") {
		t.Errorf("DM lines = %q", got)
	}
	// Same text typed here while a copy from the phone is in flight.
	n.state.Buffer("#go")
	pending := a.queuePending(n, "#go", "same", false)
	_ = pending
	a.ircMessage(n, irc.Message{Prefix: "me!u@h", Command: "PRIVMSG", Params: []string{"#go", "other text"}, Tags: map[string]string{"msgid": "a4"}})
	if got := chat("#go"); !strings.Contains(got, "other text") {
		t.Errorf("line lost while a send was pending: %q", got)
	}
}
