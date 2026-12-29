package webbridge

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func TestSnapshotIsolationAndSlowReader(t *testing.T) {
	f := NewFeed()
	defer f.Close()
	f.Publish([]Network{{ID: 1, Buffers: []Buffer{{ID: 2, Lines: []Line{{Text: "original"}}}}}})
	first, err := f.Snapshot(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	first.Networks[0].Name = "changed"
	first.Networks[0].Buffers[0].Name = "changed"
	first.Networks[0].Buffers[0].Lines[0].Text = "changed"
	second, err := f.Snapshot(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	b, ok := second.Lookup(1, 2)
	if !ok || second.Networks[0].Name != "" || b.Name != "" || b.Lines[0].Text != "original" {
		t.Fatal(second)
	}
	for i := range 1000 {
		f.Publish([]Network{{ID: uint64(i + 1)}})
	}
	latest, err := f.Snapshot(t.Context(), first.Revision)
	if err != nil || latest.Revision != 1001 || latest.Networks[0].ID != 1000 {
		t.Fatal(latest, err)
	}
}

func TestWaitingReaders(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := NewFeed()
		wait := func(ctx context.Context, after uint64) <-chan error {
			done := make(chan error, 1)
			go func() { _, err := f.Snapshot(ctx, after); done <- err }()
			return done
		}
		ctx, cancel := context.WithCancel(t.Context())
		one, two, three := wait(ctx, 0), wait(t.Context(), 0), wait(t.Context(), 0)
		synctest.Wait()
		cancel()
		if err := <-one; !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		f.Publish(nil)
		if err := <-two; err != nil {
			t.Fatal(err)
		}
		if err := <-three; err != nil {
			t.Fatal(err)
		}
		pending := wait(t.Context(), 1)
		synctest.Wait()
		f.Close()
		f.Close()
		f.Publish(nil)
		if err := <-pending; !errors.Is(err, ErrClosed) {
			t.Fatal(err)
		}
		if _, err := f.Snapshot(t.Context(), 0); !errors.Is(err, ErrClosed) {
			t.Fatal(err)
		}
	})
}

func TestUnreadDepthBeforeWindowing(t *testing.T) {
	f := NewFeed()
	defer f.Close()
	f.Publish([]Network{{ID: 1, Buffers: []Buffer{
		{ID: 2, Unread: 20, Lines: []Line{{Text: "read"}, {Text: "incoming", Unread: true}, {Text: "echo"}, {Text: "new", Unread: true}}},
		{ID: 3, Unread: 2, Lines: []Line{{Text: "only a local echo"}}},
	}}})
	for _, tc := range []struct {
		id           uint64
		limit, depth int
	}{{2, 1, 3}, {2, 4, 3}, {3, 1, 0}, {9, 1, 0}} {
		snap, err := f.View(t.Context(), 1, tc.id, tc.limit)
		if err != nil {
			t.Fatal(err)
		}
		for _, b := range snap.Networks[0].Buffers {
			if b.ID != tc.id {
				if b.UnreadDepth != 0 || len(b.Lines) != 0 {
					t.Fatal("unselected details", b)
				}
			} else if b.UnreadDepth != tc.depth || len(b.Lines) != tc.limit {
				t.Fatal(b)
			}
		}
	}
}

func TestHighlightsStayScopedAndOrdered(t *testing.T) {
	f := NewFeed()
	defer f.Close()
	lines := make([]Line, 201)
	for i := range lines {
		lines[i] = Line{At: time.Unix(int64(i), 0), Text: "highlight", Highlight: true}
	}
	lines = append(lines, Line{Text: "ordinary"})
	f.Publish([]Network{
		{ID: 1, Buffers: []Buffer{{ID: 2, Name: "#a", ReadTarget: 3, Typing: "hidden", Members: []Member{{Nick: "ann"}}, Lines: lines}}},
		{ID: 4, Buffers: []Buffer{{ID: 5, Name: "#a", Lines: []Line{{At: time.Unix(200, 0), Highlight: true, Text: "latest"}}}}},
	})
	snap, err := f.Highlights(t.Context())
	if err != nil || len(snap.Mentions) != 200 {
		t.Fatal(err, len(snap.Mentions))
	}
	if snap.Mentions[0].Line.At.Unix() != 2 || snap.Mentions[199].Network != 4 || snap.Mentions[199].Buffer != 5 || snap.Mentions[199].Line.Text != "latest" {
		t.Fatal("incorrect order or origin")
	}
	b, _ := snap.Lookup(1, 2)
	if b.Typing != "" || len(b.Lines) != 0 || b.ReadTarget != 0 || len(b.Members) != 0 {
		t.Fatal("channel details exposed in the highlights index")
	}
	view, err := f.View(t.Context(), 1, 2, 100)
	b, _ = view.Lookup(1, 2)
	if err != nil || b.ReadTarget != 3 || b.Typing != "hidden" || len(b.Lines) != 100 || len(view.Mentions) != 0 {
		t.Fatal("highlights modified the original view")
	}
}
