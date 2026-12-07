package ui

import (
	"strings"
	"testing"
	"time"
)

func TestTabShowsHighlightsFromAnotherNetwork(t *testing.T) {
	s, watching, _, _ := scriptFixture(t, nil)
	s.setUnified(false)
	other := makeView(watching.app, watching.w)
	other.profile = connectionProfile{ID: "irc2", Name: "OFTC"}
	s.attach(other)
	s.activate(watching)
	tab := func(v *view) string {
		for _, n := range s.networks {
			if n.view == v {
				return n.item.Text
			}
		}
		return ""
	}
	other.ensureBuffer("#debian", false)
	other.addLine("#debian", chatLine{Author: "bob", Text: "hello"}, true)
	if got := tab(other); got != "OFTC · offline •" {
		t.Errorf("unread only: %q", got)
	}
	other.addLine("#debian", chatLine{Author: "bob", Text: "ping alice", Highlight: true}, true)
	other.addLine("#debian", chatLine{Author: "carol", Text: "alice?", Highlight: true}, true)
	if got := tab(other); got != "OFTC · offline · 2!" {
		t.Errorf("highlighted: %q", got)
	}
	// The watched network gets no counter. Its sidebar has one.
	watching.addLine("#go", chatLine{Author: "dave", Text: "hi", Highlight: true}, true)
	if got := tab(watching); strings.Contains(got, "!") {
		t.Errorf("active tab: %q", got)
	}
	// Switching over and reading clears it.
	s.activate(other)
	other.jumpBuffer("#debian")
	if got := tab(other); got != "OFTC · offline" {
		t.Errorf("after reading: %q", got)
	}
}

func TestTabsStayPlainWithTheUnifiedSidebar(t *testing.T) {
	s, watching, _, _ := scriptFixture(t, nil)
	other := makeView(watching.app, watching.w)
	other.profile = connectionProfile{ID: "irc2", Name: "OFTC"}
	s.attach(other)
	s.activate(watching)
	other.ensureBuffer("#debian", false)
	other.addLine("#debian", chatLine{Author: "bob", Text: "ping", Highlight: true}, true)
	for _, n := range s.networks {
		if n.view == other && strings.Contains(n.item.Text, "!") {
			t.Errorf("label %q", n.item.Text)
		}
	}
}

func TestMentionsRowSitsAtTheTopOfTheNetworkListAndIsOptional(t *testing.T) {
	s, one, _ := unifiedFixture(t)
	rows := one.sidebarEntries()
	if len(rows) == 0 || rows[0].pane != "mentions" {
		t.Fatalf("no Mentions row first: %+v", rows)
	}
	if len(rows) != len(s.entries())+len(s.paneRows()) {
		t.Errorf("the row must be the only addition: %d vs %d", len(rows), len(s.entries()))
	}
	row := newSidebarItem()
	row.set(rows[0])
	if row.label.Text != "Mentions" {
		t.Errorf("label = %q", row.label.Text)
	}
	one.mentionsUnseen = 3
	row.set(rows[0])
	if row.label.Text != "Mentions · 3" {
		t.Errorf("label with unseen mentions = %q", row.label.Text)
	}
	s.setMentionsRow(false)
	for _, r := range one.sidebarEntries() {
		if r.pane == "mentions" {
			t.Error("the row should be gone when turned off")
		}
	}
	if s.app.Preferences().BoolWithFallback("mentionsInList", true) {
		t.Error("the choice should be saved")
	}
}

func TestMentionsOpenInsideTheClientAndCloseWhenABufferIsPicked(t *testing.T) {
	s, one, two := unifiedFixture(t)
	one.ensureBuffer("#same", false)
	one.target = "#same"
	s.activate(one)
	s.openMentions()
	if s.pane != "mentions" || !one.mentionsPane.Visible() || one.scroll.Visible() {
		t.Fatal("the mentions buffer should replace the chat pane")
	}
	if one.title.Text != "Mentions" || !one.input.Disabled() {
		t.Errorf("header %q, input disabled %v", one.title.Text, one.input.Disabled())
	}
	one.render() // an unrelated redraw must not undo it
	if one.title.Text != "Mentions" || !one.mentionsPane.Visible() {
		t.Error("a redraw replaced the mentions buffer")
	}
	two.selectBuffer("#same")
	if s.pane != "" || one.mentionsPane.Visible() || !one.scroll.Visible() || one.input.Disabled() {
		t.Error("picking a buffer should bring the chat pane back")
	}
	if one.title.Text == "Mentions" {
		t.Error("title still says Mentions")
	}
}

func TestMentionsBufferListsHighlightsFromEveryNetwork(t *testing.T) {
	s, one, two := unifiedFixture(t)
	for _, v := range []*view{one, two} {
		v.ensureBuffer("#same", false)
		v.history["#same"] = []chatLine{{ID: 1, At: time.Now(), Author: "mira", Text: "hello " + v.nick, Highlight: true, Unread: true}}
		v.mentions = []mentionRef{{"#same", 1}}
		v.nextID = 2
	}
	s.openMentions()
	if got := len(s.active.view.mentionRows); got != 2 {
		t.Fatalf("expected a row per network, got %d", got)
	}
	if one.mentionsUnseen != 0 || two.mentionsUnseen != 0 {
		t.Error("opening the buffer should count them as seen")
	}
}
