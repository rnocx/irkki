//go:build cgo && !ci

package gioui

import (
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
)

func eventBuffer(t *testing.T) (*App, *network, *core.Buffer, *bufView) {
	t.Helper()
	a, err := newApp()
	if err != nil {
		t.Fatal(err)
	}
	sn := a.mgr.Add(core.Profile{ID: "e", Name: "E", Address: "x:1", Nick: "me"})
	n := a.netOf(sn)
	b := n.State.Buffer("#c")
	base := time.Date(2025, 3, 1, 10, 0, 0, 0, time.Local)
	add := func(min int, kind core.EventKind, text string, hl bool) {
		b.Add(core.Entry{Text: text, At: base.Add(time.Duration(min) * time.Minute), Kind: kind, Highlight: hl})
	}
	add(0, core.EventNone, "<a> hi", false)
	add(1, core.EventJoin, "* b joined #c", false)
	add(2, core.EventJoin, "* c joined #c", false)
	add(3, core.EventQuit, "* d quit", false)
	add(4, core.EventNone, "<a> hello", false)
	add(5, core.EventJoin, "* e joined #c", false) // a lone event is not a group
	add(6, core.EventNone, "<a> again", false)
	add(7, core.EventPart, "* f left #c", false)
	add(8, core.EventJoin, "* g joined #c", true) // a highlight is never folded
	add(9, core.EventPart, "* h left #c", false)
	return a, n, b, n.view("#c")
}

func TestGroupRunsFoldAndOpen(t *testing.T) {
	a, _, b, v := eventBuffer(t)
	idx := a.visibleEntries(v, b, false)
	// hi, [b c d folded to b], hello, e, again, f, g(hl), h
	if len(idx) != 8 {
		t.Fatalf("rows = %d (%v), want 8", len(idx), idx)
	}
	g := v.groups[idx[1]]
	if g == nil || len(g.members) != 3 || g.summary() != "2 joins · 1 quit" {
		t.Fatalf("group = %+v", g)
	}
	if len(v.groups) != 1 {
		t.Errorf("only one run has two or more events, got %d groups", len(v.groups))
	}
	v.toggleGroup(g, b)
	idx = a.visibleEntries(v, b, false)
	if len(idx) != 10 {
		t.Errorf("an open group lists its lines: %d rows", len(idx))
	}
	v.toggleGroup(v.groups[idx[1]], b)
	if idx = a.visibleEntries(v, b, false); len(idx) != 8 {
		t.Errorf("closing again: %d rows", len(idx))
	}
	v.setAllGroups(true)
	if idx = a.visibleEntries(v, b, false); len(idx) != 10 {
		t.Errorf("expand all: %d rows", len(idx))
	}
}

func TestGroupsHonourDayChangeAndMarker(t *testing.T) {
	a, _, b, v := eventBuffer(t)
	// Move the third event of the first run to the next day.
	b.Entries[3].At = b.Entries[3].At.Add(24 * time.Hour)
	idx := a.visibleEntries(v, b, false)
	if g := v.groups[idx[1]]; g == nil || len(g.members) != 2 {
		t.Errorf("a day change must end the run: %+v", g)
	}
	// An unread marker between two events splits the run as well.
	v.visFor = visKey{}
	v.divider, v.hasDivider = b.Entries[2].At, true
	idx = a.visibleEntries(v, b, false)
	if v.groups[idx[1]] != nil {
		t.Error("the New messages marker must not sit inside a group")
	}
}

func TestEventModes(t *testing.T) {
	a, _, b, v := eventBuffer(t)
	a.eventsCommand("individual")
	if idx := a.visibleEntries(v, b, false); len(idx) != 10 || len(v.groups) != 0 {
		t.Errorf("individual: %d rows, %d groups", len(idx), len(v.groups))
	}
	a.eventsCommand("hidden")
	if idx := a.visibleEntries(v, b, false); len(idx) != 3 {
		t.Errorf("hidden shows only chat: %d rows", len(idx))
	}
	a.eventsCommand("grouped")
	if idx := a.visibleEntries(v, b, false); len(idx) != 8 {
		t.Errorf("grouped: %d rows", len(idx))
	}
	a.eventsCommand("off")
	if a.showEvents {
		t.Error("/events off must hide")
	}
	a.eventsCommand("on")
	if !a.showEvents || a.individualEvents {
		t.Error("/events on restores grouped mode")
	}
}

func TestQuietCommandTogglesPref(t *testing.T) {
	a, _, _, _ := eventBuffer(t)
	a.quietCommand("")
	if !a.mgr.Prefs.QuietEvents {
		t.Fatal("/quiet should switch the filter on")
	}
	a.quietCommand("")
	if a.mgr.Prefs.QuietEvents {
		t.Fatal("/quiet again should switch it off")
	}
}

func TestJumpOpensFoldedGroup(t *testing.T) {
	a, n, b, v := eventBuffer(t)
	a.sel = selection{n, "#c"}
	idx := a.visibleEntries(v, b, false)
	v.jumpKey = rowKey(b.Entries[2]) // inside the folded run
	a.applyJump(v, b, idx)
	if v.jumpKey == "" {
		t.Fatal("the jump should be retried after opening the group")
	}
	idx = a.visibleEntries(v, b, false)
	a.applyJump(v, b, idx)
	if v.jumpKey != "" {
		t.Error("the jump should land once the group is open")
	}
}
