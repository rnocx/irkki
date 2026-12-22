package session

import (
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
)

func TestQuietEventsKeepRecentSpeakersOnly(t *testing.T) {
	m := NewManager()
	m.Lock()
	defer m.Unlock()
	n := m.Add(core.Profile{ID: "q", Name: "Q", Address: "x:1", Nick: "me"})
	n.State.Buffer("#go")
	feed := func(line string) {
		msg, err := irc.Parse(line)
		if err != nil {
			t.Fatal(err)
		}
		n.handleIRC(n.Gen, irc.Event{Message: msg})
	}
	feed(":me!m@h JOIN #go")
	feed(":stranger!s@h JOIN #go")
	if !strings.Contains(entries(n, "#go"), "stranger joined") {
		t.Fatalf("with quiet off every join shows: %q", entries(n, "#go"))
	}
	m.Prefs.QuietEvents = true
	feed(":lurker!l@h JOIN #go")
	feed(":lurker!l@h PART #go")
	feed(":lurker2!l@h JOIN #go")
	feed(":lurker2!l@h QUIT :bye")
	if strings.Contains(entries(n, "#go"), "lurker") {
		t.Errorf("a quiet user's membership lines must be dropped: %q", entries(n, "#go"))
	}
	feed(":talker!t@h JOIN #go")
	feed(":talker!t@h PRIVMSG #go :hello")
	feed(":talker!t@h PART #go")
	if !strings.Contains(entries(n, "#go"), "talker left") {
		t.Errorf("a recent speaker's part must show: %q", entries(n, "#go"))
	}
	// Dropping a line must not corrupt the roster.
	feed(":lurker3!l@h JOIN #go")
	found := false
	for _, mem := range n.State.Roster.Members("#go") {
		found = found || mem.Nick == "lurker3"
	}
	if !found {
		t.Error("a dropped JOIN line must still add the member to the roster")
	}
	n.LastSpoke[n.Fold("old")] = time.Now().Add(-time.Hour)
	feed(":old!o@h JOIN #go")
	if strings.Contains(entries(n, "#go"), "old joined") {
		t.Error("someone who spoke an hour ago counts as quiet")
	}
}
