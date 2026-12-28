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
		s.heights[i] = rowSize{height: 20}
	}
	h := hooks(2)
	h.press(2, false)
	hooks(5).press(5, true)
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
	// Extending upwards past the anchor selects the other way round.
	h.press(2, false)
	hooks(0).press(0, true)
	if a.selectedLines() == got || len(strings.Split(a.selectedLines(), "\n")) != 3 {
		t.Errorf("upward drag: %q", a.selectedLines())
	}
	// Shift+click extends from the anchor, a plain click in a row clears.
	hooks = a.rowHooks(v, b, idx)
	hooks(7).press(7, true)
	if n := len(strings.Split(a.selectedLines(), "\n")); n != 6 {
		t.Errorf("shift-click selected %d lines", n)
	}
	hooks = a.rowHooks(v, b, idx)
	hooks(1).press(1, false)
	if a.hasRowSelection() || a.selectedLines() != "" {
		t.Error("plain click did not clear")
	}
	// Clicking a row and shift-clicking another selects the range between.
	hooks = a.rowHooks(v, b, idx)
	hooks(3).press(3, false)
	hooks = a.rowHooks(v, b, idx)
	hooks(4).press(4, true)
	if n := len(strings.Split(a.selectedLines(), "\n")); n != 2 || !a.hasRowSelection() {
		t.Errorf("click+shift-click selected %d lines", n)
	}
	a.clearRowSelection()
	if a.hasRowSelection() {
		t.Error("clear failed")
	}
}

// A multi-row drag includes the visible columns of rows it crosses.
func TestDragFromMessageTextIncludesCrossedColumns(t *testing.T) {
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
	if !strings.Contains(got, "\n") || !strings.Contains(got, ":") {
		t.Errorf("expected message text across rows: %q", got)
	}
}

// A click that wobbles by a pixel must still reach the link or preview chip
// under it, while a longer drag is taken over for text selection.
func TestRowDragNeedsTravelBeforeClaiming(t *testing.T) {
	a := demoApp(t)
	for _, c := range []struct {
		move    float32
		clicked bool
	}{{1, true}, {3, true}, {8, false}} {
		var chip widget.Clickable
		claimed := false
		sel := &rowSel{drawn: map[int]rowSize{}}
		hook := &rowHook{sel: sel, key: "k", gutter: 10,
			press:   func(int, bool) { sel.pressed = true },
			claim:   func(int) { claimed, sel.pressed = true, false },
			drag:    func(int, f32.Point) {},
			release: func() { sel.pressed = false },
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

func TestMessageDragCopiesExactText(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	n := a.networks()[0]
	a.selectBuffer(n, "#irkki")
	_, b := a.currentBuffer()
	a.hideStamps = false
	a.nickPrefix, a.nickSuffix = "", ""
	a.showModes = false
	b.Entries = []core.Entry{
		{Text: "<one> 0123456789"},
		{Text: "<two> abc\x02def\x02ghi"},
		{Text: "<three> 01234567890123456789"},
	}
	v := n.view("#irkki")
	idx := a.visibleEntries(v, b, false)
	router := new(input.Router)
	var gutter int
	var top [3]int
	frame := func() {
		gtx := testGtx(600, 400)
		gtx.Source = router.Source()
		gtx.Constraints.Min.Y = 0
		hooks := a.rowHooks(v, b, idx)
		y := 0
		for i, e := range b.Entries {
			top[i] = y
			tr := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
			h := hooks(i)
			if i == 2 {
				gtx.Constraints.Max.X = gutter + 100
			}
			dims := a.layoutLine(gtx, e, "", 8, h)
			tr.Pop()
			gutter = h.gutter
			y += dims.Size.Y
		}
		router.Frame(gtx.Ops)
	}
	frame()
	frame()
	// Measure an actual glyph at this font size, independent of the platform font.
	var line bodyLayout
	line.label(testGtx(600, 400), a.mono(chatSize, a.col.Fg, "0123456789"), image.Point{})
	x := func(i int) float32 { return float32(gutter + line.clusters[i].rect.Min.X + 1) }
	pt := func(row, col int) f32.Point { return f32.Pt(x(col), float32(top[row]+8)) }
	var at time.Duration
	send := func(kind pointer.Kind, p f32.Point) {
		at += time.Second
		router.Queue(pointer.Event{Kind: kind, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: p, Time: at})
		frame()
	}
	check := func(from, to f32.Point, want string) {
		t.Helper()
		send(pointer.Move, from)
		send(pointer.Press, from)
		send(pointer.Move, to)
		send(pointer.Release, to)
		frame()
		if got := a.selectedLines(); got != want {
			t.Errorf("%v to %v copied %q, want %q", from, to, got, want)
		}
	}
	check(pt(0, 2), pt(0, 6), "23456")
	check(pt(0, 6), pt(0, 2), "23456")
	check(pt(1, 2), pt(1, 7), "cdefgh")
	stamp := b.Entries[1].At.Local().Format("15:04:05")
	check(pt(0, 7), pt(1, 4), "789\n"+stamp+"      two  abcde")
	check(pt(1, 4), pt(0, 7), "789\n"+stamp+"      two  abcde")
	check(f32.Pt(7, 8), f32.Pt(7+float32(line.clusters[4].rect.Min.X), 8), stamp[:5])
	nick := f32.Pt(float32(gutter-14-line.clusters[3].rect.Min.X+2), 8)
	check(nick, pt(0, 2), "one  012")
	check(pt(0, 2), nick, "one  012")
	// Continue to the end of the second visual line of a single wrapped message.
	last := v.rowSelection().drawn[2].height
	if last <= top[1] {
		t.Fatal("message did not wrap")
	}
	check(pt(2, 5), f32.Pt(float32(gutter+97), float32(top[2]+last-5)), "567890123456789")
	a.hideStamps = true
	a.nickPrefix, a.nickSuffix = "<", ">"
	frame()
	frame()
	if got := a.selectedLines(); got != "567890123456789" {
		t.Errorf("changed gutter shifted selection: %q", got)
	}
	check(pt(0, 7), pt(1, 4), "789\n   <two>  abcde")
	check(pt(1, 4), pt(0, 7), "789\n   <two>  abcde")
}

func TestDragAcrossMessageDivider(t *testing.T) {
	s := rowSel{heights: map[int]rowSize{0: {height: 20}, 1: {before: 30, height: 40}, 2: {height: 20}}}
	if row, y, _ := s.rowAt(0, 57, 3); row != 1 || y != 7 {
		t.Fatalf("down: row %d y %v", row, y)
	}
	if row, y, _ := s.rowAt(2, -79, 3); row != 0 || y != 11 {
		t.Fatalf("up: row %d y %v", row, y)
	}
}
