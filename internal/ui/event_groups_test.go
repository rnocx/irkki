package ui

import (
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/rnocx/irkki/internal/core"
)

func TestEventGroupsLiveAndExpanded(t *testing.T) {
	_, v, _, _ := scriptFixture(t, nil)
	if v.eventMode() != eventsGrouped || v.quietEvents || v.nickPanel.Visible() || !v.memberButton.Visible() {
		t.Fatal("unexpected channel defaults")
	}
	serverLine(t, v, ":iris!i@host JOIN #go")
	if len(v.feed.Objects) != 1 || v.allEvents.Visible() {
		t.Fatal("single event was grouped")
	}
	serverLine(t, v, ":bob!b@host JOIN #go")
	first := v.feed.Objects[0]
	for _, msg := range []string{":bob!b@host PART #go :Back later", ":iris!i@host QUIT :Ping timeout"} {
		serverLine(t, v, msg)
	}
	if len(v.feed.Objects) != 1 || !v.allEvents.Visible() || v.feed.Objects[0] != first {
		t.Fatal("live burst did not fold", len(v.feed.Objects))
	}
	summary := v.feed.Objects[0].(*fyne.Container).Objects[0].(*widget.Button)
	if summary.Text != "2 joins · 1 part · 1 quit" {
		t.Fatal(summary.Text)
	}
	test.Tap(summary)
	if len(v.feed.Objects) != 5 || v.allEvents.Text != "Collapse all" {
		t.Fatal("missing details")
	}
	if !strings.Contains(v.feed.Objects[3].(*messageBox).line.Text, "Back later") || !strings.Contains(v.feed.Objects[4].(*messageBox).line.Text, "Ping timeout") {
		t.Fatal("lost reasons")
	}
	serverLine(t, v, ":lea JOIN #go")
	if len(v.feed.Objects) != 6 {
		t.Fatal("live event closed an open group")
	}
	serverLine(t, v, ":lea PRIVMSG #go :Hello")
	serverLine(t, v, ":sam JOIN #go")
	serverLine(t, v, ":tom JOIN #go")
	if len(v.feed.Objects) != 8 || v.allEvents.Text != "Expand all" {
		t.Fatal("chat did not separate groups")
	}
	test.Tap(v.allEvents)
	if len(v.feed.Objects) != 10 {
		t.Fatal("expand all")
	}
	v.jumpBuffer("#design")
	if v.allEvents.Visible() {
		t.Fatal("group control leaked to another buffer")
	}
	v.jumpBuffer("#go")
	if !v.groupsOpen {
		t.Fatal("lost expanded groups on buffer switch")
	}
	test.Tap(v.allEvents)
	if len(v.feed.Objects) != 3 || len(v.history["#go"]) != 8 {
		t.Fatal("collapse changed history")
	}
	test.Tap(v.memberButton)
	if !v.nickPanel.Visible() || !v.allEvents.Visible() {
		t.Fatal("member toggle broke group controls")
	}
}

func TestEventGroupsModesAndSearch(t *testing.T) {
	s, v, _, _ := scriptFixture(t, nil)
	for _, m := range []string{":lea JOIN #go", ":bob JOIN #go", ":lea PART #go :lunch"} {
		serverLine(t, v, m)
	}
	v.eventSelect.SetSelected(eventsIndividual)
	if len(v.feed.Objects) != 3 || !v.app.Preferences().Bool("individualEvents") {
		t.Fatal("individual preference")
	}
	v.eventSelect.SetSelected(eventsHidden)
	if len(v.feed.Objects) != 0 || !v.app.Preferences().Bool("hideEvents") {
		t.Fatal("hidden preference")
	}
	v.send("/events on")
	if v.eventSelect.Selected != eventsIndividual || len(v.feed.Objects) != 4 {
		t.Fatal("events on should restore individual mode")
	}
	v.eventSelect.SetSelected(eventsGrouped)
	if len(v.feed.Objects) != 2 {
		t.Fatal("could not restore grouping")
	}
	v.send("/find lunch")
	if s.review == nil || len(s.review.rows) != 1 || v.allEvents.Visible() {
		t.Fatal("search did not find folded event")
	}
	s.review.jump(0)
	if !v.groupsOpen || len(v.selRows) != 1 || !strings.Contains(v.selRows[0].line.Text, "lunch") {
		t.Fatal("search failed to reveal event")
	}
	v.setBufferFlag("#go", core.FlagHideEvents, true)
	if len(v.feed.Objects) != 1 || v.allEvents.Visible() {
		t.Fatal("local hide should override grouped mode")
	}
}

func TestEventGroupsRespectBoundaries(t *testing.T) {
	v := featureView(t)
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.Local)
	lines := []chatLine{{ID: 1, Kind: core.EventJoin, At: at}, {ID: 2, Kind: core.EventPart, At: at}, {ID: 3, Kind: core.EventQuit, At: at}}
	if v.eventEnd(lines, 0, 2) != 1 {
		t.Fatal("crossed recovery marker")
	}
	v.divider = 3
	if v.eventEnd(lines, 0, 0) != 2 {
		t.Fatal("crossed unread marker")
	}
	v.divider = 0
	for _, next := range []chatLine{{Kind: core.EventJoin, At: at.AddDate(0, 0, 1)}, {Kind: core.EventJoin, Highlight: true, At: at}, {Kind: core.EventMode, At: at}} {
		lines[1] = next
		if v.eventEnd(lines, 0, 0) != 1 {
			t.Fatal(next)
		}
	}
}
