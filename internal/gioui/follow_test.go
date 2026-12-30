//go:build cgo && !ci

package gioui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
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

func TestPageKeysMoveMostOfAPage(t *testing.T) {
	r := newKeyRig(t)
	a := r.a
	a.mgr.Lock()
	n := a.networks()[0]
	a.selectBuffer(n, "#irkki")
	b, v := n.State.Buffer("#irkki"), n.view("#irkki")
	base := b.Entries[len(b.Entries)-1].At
	for i := range 300 {
		// Every fifth line wraps, so rows differ in height.
		text := fmt.Sprintf("<kai> message number %d", i)
		if i%5 == 0 {
			text += strings.Repeat(" and some more words", 20)
		}
		b.Add(core.Entry{Text: text, At: base.Add(time.Duration(i+1) * time.Second)})
	}
	a.mgr.Unlock()
	r.frames(3)
	last := func() int { return v.list.Position.First + v.list.Position.Count - 1 }

	page := v.list.Position.Count
	bottom, top := last(), v.list.Position.First
	r.key(key.NamePageUp, 0)
	r.frames(2)
	if moved := bottom - last(); moved < page/2 {
		t.Fatalf("Page Up moved %d of %d rows", moved, page)
	}
	if last() <= top {
		t.Fatal("Page Up skipped lines")
	}
	r.key(key.NamePageDown, 0)
	r.frames(2)
	if last() != bottom || v.list.Position.BeforeEnd {
		t.Fatal("Page Down should return to the bottom and follow")
	}
	for range 60 {
		r.key(key.NamePageUp, 0)
		r.frames(1)
	}
	if p := v.list.Position; p.First != 0 || p.Offset != 0 {
		t.Fatalf("not at the top: %+v", p)
	}
}
