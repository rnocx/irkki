package core

import (
	"testing"
	"time"
)

// tiedBuffer holds a line, a mention and another line, all unread. The last one
// is offset from the mention by after. The first always shares its time.
func tiedBuffer(after time.Duration) (*Buffer, time.Time) {
	b := NewState("me").Buffer("#other")
	at := time.Unix(1700000000, 0)
	b.Add(Entry{Text: "before", At: at, Unread: true, Live: true})
	b.Add(Entry{Text: "me: two", At: at, Unread: true, Highlight: true, Live: true})
	b.Add(Entry{Text: "chatter", At: at.Add(after), Unread: true, Live: true})
	return b, at
}

func TestMarkHighlightsReadGoesByPositionOnSharedTimestamps(t *testing.T) {
	b, at := tiedBuffer(0)
	read, changed := b.MarkHighlightsRead()
	if !changed || !read.Equal(at) {
		t.Fatalf("position %v changed %v", read, changed)
	}
	for i, want := range []bool{false, false, true} {
		if b.Entries[i].Unread != want {
			t.Errorf("%q: unread %v, want %v", b.Entries[i].Text, b.Entries[i].Unread, want)
		}
	}
	if b.Unread != 1 || b.Highlights != 0 {
		t.Errorf("unread %d highlights %d", b.Unread, b.Highlights)
	}
	// Reading the whole buffer at that same time still takes the tied line.
	b.MarkRead(at)
	if b.Unread != 0 {
		t.Errorf("after a full read: unread %d", b.Unread)
	}
}

func TestMarkHighlightsReadTreatsTiedAndLaterLinesAlike(t *testing.T) {
	counts := func(after time.Duration) [4]int {
		b, _ := tiedBuffer(after)
		b.SetHotlist(7, 3)
		b.MarkHighlightsRead()
		return [4]int{b.Unread, b.Highlights, b.hotHighlights, b.seenHighlights}
	}
	if later, tied := counts(time.Second), counts(0); later != tied {
		t.Errorf("unread, highlights, hot, seen: %v with a later line, %v with a tied one", later, tied)
	}
}
