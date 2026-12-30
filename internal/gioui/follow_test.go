//go:build cgo && !ci

package gioui

import (
	"fmt"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"github.com/rnocx/irkki/internal/core"
)

func TestTranscriptFollowsFromTheBottomOnly(t *testing.T) {
	r := newKeyRig(t)
	a := r.a
	a.mgr.Lock()
	n := a.networks()[0]
	a.selectBuffer(n, "#irkki")
	b, v := n.State.Buffer("#irkki"), n.view("#irkki")
	// Dated after the demo lines, so each one lands at the bottom.
	base, next := b.Entries[len(b.Entries)-1].At, 0
	add := func() {
		next++
		b.Add(core.Entry{Text: fmt.Sprintf("<kai> message number %d", next), At: base.Add(time.Duration(next) * time.Second)})
	}
	for range 200 {
		add()
	}
	a.mgr.Unlock()
	r.frames(3)
	wheel := func(d float32) {
		r.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(640, 300), Scroll: f32.Pt(0, d)})
		r.frames(2)
	}
	arrive := func() {
		a.mgr.Lock()
		add()
		a.mgr.Unlock()
		r.frames(2)
	}
	atEnd := func() bool { p := v.list.Position; return !p.BeforeEnd && p.First+p.Count == len(v.visible) }

	wheel(-900)
	first := v.list.Position.First
	arrive()
	if atEnd() || v.list.Position.First != first {
		t.Fatal("a new message moved the transcript while reading back")
	}
	wheel(5000)
	arrive()
	if !atEnd() {
		t.Fatal("not following after scrolling to the bottom")
	}
	// A nudge or a scrollbar drag can end just short of the last pixel. It looks
	// like the bottom, so it has to behave like it.
	for _, d := range []float32{-3, -12, -25} {
		wheel(d)
		if !v.list.Position.BeforeEnd {
			t.Fatalf("a scroll of %v should move the transcript", d)
		}
		arrive()
		if !atEnd() {
			t.Errorf("not following from %v pixels above the bottom", -d)
		}
	}
	// Small steps still add up to scrolling away.
	for range 40 {
		wheel(-3)
	}
	arrive()
	if atEnd() {
		t.Error("slow scrolling was pulled back to the bottom")
	}
}
