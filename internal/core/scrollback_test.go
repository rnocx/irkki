package core

import (
	"fmt"
	"testing"
	"time"
)

func fill(b *Buffer, n int, unread bool) {
	base := time.Unix(1_700_000_000, 0)
	for i := 0; i < n; i++ {
		b.Add(Entry{Text: fmt.Sprintf("line %d", i), At: base.Add(time.Duration(i) * time.Second), Unread: unread, Highlight: i%10 == 0})
	}
}

func TestTerminalStateKeepsTheOriginalLimit(t *testing.T) {
	s := NewState("me")
	if s.Limit() != 1000 {
		t.Fatalf("default limit = %d, want 1000", s.Limit())
	}
	b := s.Buffer("#a")
	fill(b, 1500, false)
	if len(b.Entries) != 1000 || len(b.Lines) != 1000 || b.Dropped != 500 {
		t.Fatalf("entries=%d lines=%d dropped=%d", len(b.Entries), len(b.Lines), b.Dropped)
	}
}

func TestScrollbackLimitAppliesToAddAndRebuild(t *testing.T) {
	s := NewState("me")
	s.Scrollback = 150
	b := s.Buffer("#a")
	fill(b, 400, true)
	if len(b.Entries) != 150 || b.Entries[0].Text != "line 250" {
		t.Fatalf("entries=%d first=%q", len(b.Entries), b.Entries[0].Text)
	}
	if b.Unread != 150 || b.Highlights != 15 {
		t.Fatalf("unread=%d highlights=%d", b.Unread, b.Highlights)
	}
	// An out-of-order line takes the rebuild path and must trim as well.
	b.Add(Entry{Text: "late", At: time.Unix(1_700_000_000+300, 500), Unread: true})
	if len(b.Entries) != 150 || len(b.Lines) != 150 || b.Dropped != 251 {
		t.Fatalf("after rebuild: entries=%d lines=%d dropped=%d", len(b.Entries), len(b.Lines), b.Dropped)
	}
	if b.Unread != 150 {
		t.Fatalf("unread=%d", b.Unread)
	}
}

func TestLoweringScrollbackTrimsExistingBuffers(t *testing.T) {
	s := NewState("me")
	s.Scrollback = 5000
	b := s.Buffer("#a")
	fill(b, 3000, true)
	b.MarkRead(b.Entries[1999].At) // the oldest 2000 are read
	unread := b.Unread
	s.SetScrollback(1000)
	if len(b.Entries) != 1000 || len(b.Lines) != 1000 || b.Entries[0].Text != "line 2000" {
		t.Fatalf("entries=%d first=%q", len(b.Entries), b.Entries[0].Text)
	}
	if b.Unread != unread || b.Unread != 1000 {
		t.Fatalf("unread=%d (was %d)", b.Unread, unread)
	}
	// The slice was copied, not resliced, so the memory is really given back.
	if cap(b.Entries) > 2000 {
		t.Fatalf("cap = %d", cap(b.Entries))
	}
	s.SetScrollback(100000)
	fill(b, 2000, false)
	if len(b.Entries) != 3000 {
		t.Fatalf("raising the limit lost lines: %d", len(b.Entries))
	}
}

func TestClampScrollback(t *testing.T) {
	for in, want := range map[int]int{0: 1000, 5: 100, 100: 100, 12345: 12345, 100000: 100000, 1 << 30: 100000, -4: 100} {
		if got := ClampScrollback(in); got != want {
			t.Errorf("ClampScrollback(%d) = %d, want %d", in, got, want)
		}
	}
	if DesktopScrollback(nil) != 10000 || DesktopScrollback(&DesktopSettings{}) != 10000 {
		t.Error("desktop default is not 10000")
	}
	if DesktopScrollback(&DesktopSettings{ScrollbackLines: 50}) != 100 || DesktopScrollback(&DesktopSettings{ScrollbackLines: 2_000_000}) != 100000 {
		t.Error("desktop value is not clamped")
	}
}

func TestAddRejectsDuplicateIDsAndSkipsScanWithoutOne(t *testing.T) {
	s := NewState("me")
	s.Scrollback = 20000
	b := s.Buffer("#a")
	base := time.Unix(1_700_000_000, 0)
	for i := 0; i < 5000; i++ {
		b.Add(Entry{ID: fmt.Sprint("id", i), Text: "x", At: base.Add(time.Duration(i) * time.Second)})
	}
	if b.Add(Entry{ID: "id0", Text: "again", At: base}) || b.Add(Entry{ID: "id4999", Text: "again", At: base}) {
		t.Fatal("a repeated id was added")
	}
	if !b.Add(Entry{Text: "x", At: base}) || !b.Add(Entry{Text: "x", At: base}) {
		t.Fatal("lines without an id are never duplicates")
	}
}

func BenchmarkAddAtLargeScrollback(b *testing.B) {
	s := NewState("me")
	s.Scrollback = 100000
	buf := s.Buffer("#a")
	at := time.Unix(1_700_000_000, 0)
	for i := 0; i < 100000; i++ {
		buf.Add(Entry{Text: "line", At: at.Add(time.Duration(i) * time.Second)})
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buf.Add(Entry{Text: "line", At: at.Add(time.Duration(100000+i) * time.Second)})
	}
}

func TestIDIndexSurvivesTrimReplaceAndExternalClear(t *testing.T) {
	s := NewState("me")
	s.Scrollback = 100
	b := s.Buffer("#a")
	base := time.Unix(1_700_000_000, 0)
	add := func(i int) bool {
		return b.Add(Entry{ID: fmt.Sprint("m", i), Text: "x", At: base.Add(time.Duration(i) * time.Second)})
	}
	for i := 0; i < 250; i++ {
		add(i)
	}
	if add(249) || add(150) {
		t.Fatal("a retained id was added again")
	}
	if !add(0) {
		t.Fatal("an id that was trimmed away is new again") // m0 is long gone
	}
	// Replace swaps the id; the old one is free, the new one is taken.
	if !b.Replace("m249", Entry{ID: "real", Text: "y", At: base.Add(249 * time.Second)}) {
		t.Fatal("replace failed")
	}
	if b.Add(Entry{ID: "real", At: base}) || !b.Add(Entry{ID: "m249", At: base.Add(300 * time.Second)}) {
		t.Fatal("replace did not move the id")
	}
	// Code outside the package may clear the transcript.
	b.Entries, b.Lines = nil, nil
	if !add(200) || add(200) {
		t.Fatal("index was not rebuilt after an external clear")
	}
	// Lowering the limit forgets the dropped ids too.
	for i := 300; i < 400; i++ {
		add(i)
	}
	s.SetScrollback(100)
	if !add(200) {
		t.Fatal("m200 should have been trimmed and be new again")
	}
}
