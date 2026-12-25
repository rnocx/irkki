//go:build cgo && !ci

package gioui

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/rnocx/irkki/internal/core"
)

func TestFormatPlainKeepsNickBrackets(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.Local)
	got := formatPlain(core.Entry{At: at, Text: "<alice> hi there"}, "")
	if got != "03:04:05 <alice> hi there" {
		t.Errorf("chat: %q", got)
	}
	got = formatPlain(core.Entry{At: at, Text: "* alice waves"}, "")
	if got != "03:04:05 * alice waves" {
		t.Errorf("action: %q", got)
	}
}

func TestRowSelectionAcrossRowsCopiesLines(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	n := a.networks()[0]
	a.selectBuffer(n, "#irkki")
	_, b := a.currentBuffer()
	v := n.view("#irkki")
	idx := a.visibleEntries(v, b, false)
	if len(idx) < 8 {
		t.Fatalf("demo buffer too short: %d", len(idx))
	}
	hooks := a.rowHooks(v, b, idx)
	s := v.rowSelection()
	for i := range idx { // as drawn last frame: 20px rows
		s.heights[i] = 20
	}
	h := hooks(2)
	h.press(2, false, true)
	h.drag(2, 3*20+5) // pointer over row 5
	if !s.active || s.head != rowKey(b.Entries[idx[5]]) || s.anchor != rowKey(b.Entries[idx[2]]) {
		t.Fatalf("selection: %+v", s)
	}
	h.release()
	got := a.selectedLines()
	lines := strings.Split(got, "\n")
	if len(lines) != 4 {
		t.Fatalf("copied %d lines: %q", len(lines), got)
	}
	for i, l := range lines {
		if want := formatPlain(b.Entries[idx[2+i]], ""); l != want {
			t.Errorf("line %d = %q, want %q", i, l, want)
		}
	}
	// Dragging upwards past the anchor selects the other way round.
	h.press(2, false, true)
	h.drag(2, -2*20+1)
	if a.selectedLines() == got || len(strings.Split(a.selectedLines(), "\n")) != 3 {
		t.Errorf("upward drag: %q", a.selectedLines())
	}
	// Shift+click extends from the anchor, a plain click in a row clears.
	hooks = a.rowHooks(v, b, idx)
	hooks(7).press(7, true, false)
	if n := len(strings.Split(a.selectedLines(), "\n")); n != 6 {
		t.Errorf("shift-click selected %d lines", n)
	}
	hooks = a.rowHooks(v, b, idx)
	hooks(1).press(1, false, false)
	if a.hasRowSelection() || a.selectedLines() != "" {
		t.Error("plain click did not clear")
	}
	// Clicking a row and shift-clicking another selects the range between.
	hooks = a.rowHooks(v, b, idx)
	hooks(3).press(3, false, false)
	hooks = a.rowHooks(v, b, idx)
	hooks(4).press(4, true, false)
	if n := len(strings.Split(a.selectedLines(), "\n")); n != 2 || !a.hasRowSelection() {
		t.Errorf("click+shift-click selected %d lines", n)
	}
	a.clearRowSelection()
	if a.hasRowSelection() {
		t.Error("clear failed")
	}
}

// A drag that starts on the message text selects whole lines, in the leftward
// direction too: the text widget under the pointer must not take the drag.
func TestDragFromMessageTextSelectsWholeLines(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	a.selectBuffer(a.networks()[0], "#irkki")
	a.mgr.Unlock()
	router := new(input.Router)
	frame := func() {
		gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(1400, 800)), Source: router.Source()}
		a.mgr.Lock()
		a.layoutRoot(gtx)
		a.mgr.Unlock()
		router.Frame(gtx.Ops)
	}
	send := func(kind pointer.Kind, x, y float32, at time.Duration) {
		router.Queue(pointer.Event{Kind: kind, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, y), Time: at})
		frame()
	}
	frame()
	frame()
	// Press well inside a message, then drag left past the nick and time columns
	// and down onto the rows below.
	const y = 170
	send(pointer.Move, 700, y, 0)
	send(pointer.Press, 700, y, time.Second)
	for i := 1; i <= 10; i++ {
		send(pointer.Move, 700-float32(i*45), y+float32(i*8), time.Second+time.Duration(i)*16*time.Millisecond)
	}
	send(pointer.Release, 250, y+80, 2*time.Second)
	got := a.selectedLines()
	if got == "" {
		t.Fatal("a leftward drag from the message selected no lines")
	}
	if !strings.Contains(got, ":") || !strings.Contains(got, "<") {
		t.Errorf("selection lacks the time and nick: %q", got)
	}
}

// A click that wobbles by a pixel must still reach the link or preview chip
// under it, while a longer drag is taken over for line selection.
func TestRowDragNeedsTravelBeforeClaiming(t *testing.T) {
	a := demoApp(t)
	for _, c := range []struct {
		move    float32
		clicked bool
	}{{1, true}, {3, true}, {8, false}} {
		var chip widget.Clickable
		claimed := false
		sel := &rowSel{drawn: map[int]int{}}
		hook := &rowHook{sel: sel, key: "k", gutter: 10,
			press:   func(int, bool, bool) { sel.bodyPress = true },
			claim:   func(int) { claimed, sel.bodyPress = true, false },
			drag:    func(int, float32) {},
			release: func() { sel.bodyPress = false },
		}
		router := new(input.Router)
		clicked := false
		frame := func() {
			gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(400, 20)), Source: router.Source()}
			a.layoutRow(gtx, hook, func(gtx layout.Context) layout.Dimensions {
				clicked = chip.Clicked(gtx) || clicked
				return chip.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Dimensions{Size: gtx.Constraints.Max}
				})
			})
			router.Frame(gtx.Ops)
		}
		send := func(kind pointer.Kind, x float32, at time.Duration) {
			router.Queue(pointer.Event{Kind: kind, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, 10), Time: at})
			frame()
		}
		frame()
		frame()
		send(pointer.Move, 100, 0)
		send(pointer.Press, 100, time.Second)
		send(pointer.Move, 100+c.move, time.Second+16*time.Millisecond)
		send(pointer.Release, 100+c.move, time.Second+32*time.Millisecond)
		frame()
		if clicked != c.clicked || claimed == c.clicked {
			t.Errorf("moved %v: clicked %v, claimed %v", c.move, clicked, claimed)
		}
	}
}
