package tui

import (
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
)

func TestSojuChildMentionsAppearInMentionsWindow(t *testing.T) {
	a, n := workflowFixture(t)
	n.profile = core.Profile{ID: "soju/1", Name: "Bouncer / Libera", Bouncer: "soju", ParentID: "soju", NetworkID: "1"}
	n.state.Nick = "irkki"
	n.state.Roster = irc.NewRoster()
	n.state.Buffer("#general")
	a.ircMessage(n, irc.Message{Prefix: "alice!u@h", Command: "PRIVMSG", Params: []string{"#general", "irkki: please review"}})

	entries := a.mentionEntries()
	if len(entries) != 1 || !strings.Contains(entries[0].Text, "please review") {
		t.Fatalf("soju child mention entries = %+v", entries)
	}
}

func TestMentionsAreOneTopLevelTimelineAcrossSojuNetworks(t *testing.T) {
	a, first := workflowFixture(t)
	first.profile = core.Profile{ID: "soju/1", Name: "Bouncer / Libera", Bouncer: "soju", ParentID: "soju", NetworkID: "1"}
	first.state.Nick = "irkki"
	first.state.Roster = irc.NewRoster()
	first.state.Buffer("#libera")
	a.ircMessage(first, irc.Message{Prefix: "alice!u@h", Command: "PRIVMSG", Params: []string{"#libera", "irkki: one"}})

	second := &network{profile: core.Profile{ID: "soju/2", Name: "Bouncer / OFTC", Bouncer: "soju", ParentID: "soju", NetworkID: "2"}, state: core.NewState("irkki"), closed: map[string]bool{}}
	second.state.Roster = irc.NewRoster()
	second.state.Buffer("#oftc")
	a.networks = append(a.networks, second)
	a.ircMessage(second, irc.Message{Prefix: "bob!u@h", Command: "PRIVMSG", Params: []string{"#oftc", "irkki: two"}})

	a.render()
	root := a.tree.GetRoot()
	if len(root.GetChildren()) == 0 || root.GetChildren()[0].GetReference() != a.mentionsSelection() {
		t.Fatalf("mentions is not a top-level buffer: %v", root.GetChildren())
	}
	a.selectBuffer(a.mentionsSelection())
	text := a.chat.GetText(true)
	if !strings.Contains(text, "Bouncer / Libera / #libera") || !strings.Contains(text, "Bouncer / OFTC / #oftc") {
		t.Fatalf("global mentions missing sources: %s", text)
	}
}
