//go:build cgo && !ci

package gioui

import (
	"fmt"
	"image"
	"os"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/rnocx/irkki/internal/core"
)

func fillBuffer(b *core.Buffer, from, to int) {
	base := time.Unix(1_700_000_000, 0)
	for i := from; i < to; i++ {
		b.Add(core.Entry{Text: fmt.Sprintf("<kai> message number %d", i), At: base.Add(time.Duration(i) * time.Second)})
	}
}

func TestScrollbackReloadTrimsAndRaises(t *testing.T) {
	a, path := watchApp(t)
	a.mgr.Lock()
	n := a.networks()[0]
	b := n.State.Buffer("#irkki")
	a.applyScrollback(5000)
	fillBuffer(b, 0, 3000)
	a.mgr.Unlock()

	data, _ := os.ReadFile(path)
	if err := os.WriteFile(path, append(data, []byte("\n[desktop]\nscrollback_lines = 1200\n")...), 0600); err != nil {
		t.Fatal(err)
	}
	if !a.checkConfig(path) {
		t.Fatal("edit not applied")
	}
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if len(b.Entries) != 1200 || a.mgr.Prefs.Scrollback != 1200 {
		t.Fatalf("entries=%d prefs=%d", len(b.Entries), a.mgr.Prefs.Scrollback)
	}
	// Removing the key means the desktop default, not "keep 1200".
	a.reloadConfig(core.Config{})
	if a.mgr.Prefs.Scrollback != core.DefaultDesktopScrollback || n.State.Limit() != core.DefaultDesktopScrollback {
		t.Fatalf("prefs=%d limit=%d", a.mgr.Prefs.Scrollback, n.State.Limit())
	}
	// A value out of range is clamped, never trusted.
	a.reloadConfig(core.Config{Desktop: &core.DesktopSettings{ScrollbackLines: 5}})
	if n.State.Limit() != core.MinScrollback {
		t.Fatalf("limit=%d, want %d", n.State.Limit(), core.MinScrollback)
	}
}

func TestNewNetworkUsesTheConfiguredLimit(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.mgr.SetScrollback(2500)
	sn := a.mgr.Add(core.Profile{ID: "late", Name: "late", Address: "127.0.0.1:1", Nick: "me"})
	if sn.State.Limit() != 2500 {
		t.Fatalf("new network limit = %d", sn.State.Limit())
	}
}

func TestSettingsScrollbackIsAppliedAndRejected(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.openSettings("Layout")
	s := &a.settings
	var router input.Router
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(800, 600)), Source: router.Source()}
	s.scroll.SetText("20000")
	a.scrollbackRow(gtx)
	if a.mgr.Prefs.Scrollback != 20000 || s.scrollBad {
		t.Fatalf("prefs=%d bad=%v", a.mgr.Prefs.Scrollback, s.scrollBad)
	}
	for _, bad := range []string{"50", "abc", "999999", ""} {
		s.scroll.SetText(bad)
		a.scrollbackRow(gtx)
		if a.mgr.Prefs.Scrollback != 20000 || !s.scrollBad {
			t.Fatalf("%q: prefs=%d bad=%v", bad, a.mgr.Prefs.Scrollback, s.scrollBad)
		}
	}
}

// Dropping lines at the top must not move what a reader scrolled up is looking at.
func TestKeepPlaceFollowsTrimming(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	n := a.networks()[0]
	b := n.State.Buffer("#irkki")
	a.applyScrollback(core.MinScrollback)
	fillBuffer(b, 0, 100)
	v := n.view("#irkki")
	idx := a.visibleEntries(v, b, false)
	if len(idx) != 100 {
		t.Fatalf("visible = %d", len(idx))
	}
	v.list.Position = layout.Position{First: 60, BeforeEnd: true}
	want := b.Entries[idx[60]].Text
	fillBuffer(b, 100, 130) // drops the oldest 30
	idx = a.visibleEntries(v, b, false)
	if got := b.Entries[idx[v.list.Position.First]].Text; got != want {
		t.Fatalf("top line changed from %q to %q", want, got)
	}
	// Scrolled to the very top: stays at the top.
	v.list.Position = layout.Position{First: 5, BeforeEnd: true}
	fillBuffer(b, 130, 160)
	a.visibleEntries(v, b, false)
	if v.list.Position.First != 0 {
		t.Fatalf("first = %d, want 0", v.list.Position.First)
	}
	// Following the newest line: untouched.
	v.list.Position = layout.Position{First: 40}
	fillBuffer(b, 160, 190)
	a.visibleEntries(v, b, false)
	if v.list.Position.First != 40 {
		t.Fatalf("following view moved to %d", v.list.Position.First)
	}
}

func TestFindJumpSurvivesTrimmingAndFolding(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	n := a.networks()[0]
	a.selectBuffer(n, "#irkki")
	b := n.State.Buffer("#irkki")
	a.applyScrollback(core.MinScrollback)
	fillBuffer(b, 0, 100)
	a.openSearch(false, "")
	a.search.ed.SetText("number 90")
	a.runFind()
	if len(a.search.rows) != 1 {
		t.Fatalf("rows = %+v", a.search.rows)
	}
	row := a.search.rows[0]
	fillBuffer(b, 100, 150) // 50 lines go; the match moves to a new index
	a.openSearchRow(row)
	v := n.view("#irkki")
	idx := a.visibleEntries(v, b, false)
	a.applyJump(v, b, idx)
	if got := b.Entries[idx[v.list.Position.First+2]].Text; got != row.entry.Text {
		t.Fatalf("jumped to %q, want %q", got, row.entry.Text)
	}
	// A line that has been trimmed away says so.
	a.search.ed.SetText("number 90")
	row.entry.Text = "<kai> message number 3"
	row.entry.At = time.Unix(1_700_000_003, 0)
	a.openSearchRow(row)
	a.applyJump(v, b, a.visibleEntries(v, b, false))
	if a.flash != "That line is no longer in scrollback" {
		t.Fatalf("flash = %q", a.flash)
	}
}

func TestRowSelectionBoundsAtLargeSize(t *testing.T) {
	b := &core.Buffer{}
	for i := 0; i < 5000; i++ {
		b.Entries = append(b.Entries, core.Entry{Text: fmt.Sprintf("line %d", i), At: time.Unix(1_700_000_000+int64(i), 0)})
	}
	idx := make([]int, len(b.Entries))
	for i := range idx {
		idx[i] = i
	}
	s := &rowSel{active: true, anchor: rowKey(b.Entries[4000]), head: rowKey(b.Entries[4100])}
	key := func(i int) string { return rowKey(b.Entries[idx[i]]) }
	stamp := func(i int) int64 { return stampKey(b.Entries[idx[i]]) }
	if lo, hi, ok := s.bounds(key, stamp, len(idx)); !ok || lo != 4000 || hi != 4100 {
		t.Fatalf("bounds = %d %d %v", lo, hi, ok)
	}
	// The anchor line is trimmed: the selection is gone, not shifted.
	idx = idx[4050:]
	if _, _, ok := s.bounds(key, stamp, len(idx)); ok {
		t.Fatal("selection survived its anchor being trimmed")
	}
}
