//go:build cgo && !ci

package gioui

import (
	"image"
	"io"
	"strings"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/rnocx/irkki/internal/core"
)

// A drag spans the visible columns like a terminal, regardless of which
// column it starts in. Shift-click retains explicit whole-line selection.
// The row handler owns the gesture because each Gio label only sees its own text.

// rowDragSlop is how far a press has to travel to count as a drag. It equals
// Gio's own touch slop, and since this handler reads the events first, it
// claims a drag before the row's text widget can.
const rowDragSlop = unit.Dp(3)

// rowSel is the line selection of one buffer, kept as entry keys so it
// survives new lines and history loading above the view.
type rowSel struct {
	anchor, head string
	body         *bodySelection
	active       bool
	dragging     bool
	pressed      bool            // primary button down, not yet dragged
	pressAt      f32.Point       // where it went down, in the pressed row
	heights      map[int]rowSize // visible index -> height, as drawn last frame
	drawn        map[int]rowSize // being filled in this frame
}

func (s *rowSel) clear() {
	s.body = nil
	s.anchor, s.head, s.active, s.dragging, s.pressed = "", "", false, false, false
}

// rowHook ties one drawn row to the selection of its buffer.
type rowHook struct {
	sel         *rowSel
	index       int // position among the visible rows
	key         string
	selected    bool
	first, last bool
	gutter      int // width in pixels of the time and nick columns
	press       func(i int, shift bool)
	claim       func(i int) // claim a drag after it passes the click threshold
	drag        func(i int, p f32.Point)
	release     func()
}

// rowSelection returns the buffer's selection state.
func (v *bufView) rowSelection() *rowSel {
	if v.rows == nil {
		v.rows = &rowSel{heights: map[int]rowSize{}, drawn: map[int]rowSize{}}
	}
	return v.rows
}

// bounds returns the first and last selected visible rows, or ok=false.
//
// keyAt hashes a line, which is too slow to do for every row of a 100,000-line
// buffer each frame, so stampOf (the line's time as rowKey writes it) is
// compared first and only a row with the anchor's or head's time is hashed.
func (s *rowSel) bounds(keyAt func(int) string, stampOf func(int) int64, n int) (lo, hi int, ok bool) {
	if !s.active {
		return 0, 0, false
	}
	lo, hi = -1, -1
	a, h := -1, -1
	as, hs := keyStamp(s.anchor), keyStamp(s.head)
	for i := 0; i < n && (a < 0 || h < 0); i++ {
		st := stampOf(i)
		if a < 0 && st == as && keyAt(i) == s.anchor {
			a = i
		}
		if h < 0 && st == hs && keyAt(i) == s.head {
			h = i
		}
	}
	if a < 0 || h < 0 {
		return 0, 0, false
	}
	return min(a, h), max(a, h), true
}

type rowSize struct {
	before int // new-message marker or expanded event heading
	height int // message alone
}

// rowAt maps a vertical offset from the top of row i to the row there, using
// the heights drawn last frame. over reports how far the pointer is past the
// known rows (negative above, positive below), so the caller can scroll.
func (s *rowSel) rowAt(i int, y float32, n int) (row int, local, over float32) {
	row = i
	for {
		size := s.heights[row]
		height := float32(max(size.height, 1))
		switch {
		case y < 0:
			y += float32(size.before)
			if y >= 0 {
				return row, 0, 0
			}
			prev, known := s.heights[row-1]
			if row == 0 || !known {
				return row, 0, y
			}
			row--
			y += float32(prev.height)
		case y >= height:
			next, known := s.heights[row+1]
			if row+1 >= n || !known {
				return row, height, y - height
			}
			y -= height + float32(next.before)
			if y < 0 {
				return row, height, 0
			}
			row++
		default:
			return row, y, 0
		}
	}
}

// rowHooks builds the hook factory for the rows of the buffer on screen.
func (a *App) rowHooks(v *bufView, b *core.Buffer, idx []int) func(i int) *rowHook {
	s := v.rowSelection()
	s.heights, s.drawn = s.drawn, s.heights
	for k := range s.drawn {
		delete(s.drawn, k)
	}
	keyAt := func(i int) string { return rowKey(b.Entries[idx[i]]) }
	lo, hi, on := s.bounds(keyAt, func(i int) int64 { return stampKey(b.Entries[idx[i]]) }, len(idx))
	if s.active && !on {
		s.clear() // the lines are gone (cleared buffer)
	}
	press := func(i int, shift bool) {
		k := keyAt(i)
		if shift && s.anchor != "" {
			s.body = nil
			s.pressed, s.dragging = false, false
			s.head, s.active = k, true
			a.clearRowTexts()
			return
		}
		s.clear()
		s.pressed = true
		s.anchor = k
		a.clearRowTextsExcept(k)
	}
	claim := func(i int) {
		k := keyAt(i)
		s.anchor, s.head, s.active, s.dragging, s.pressed = k, k, true, true, false
		s.body = &bodySelection{start: bodyPoint{point: s.pressAt, pending: true}}
		a.clearRowTexts()
	}
	drag := func(i int, p f32.Point) {
		if !s.dragging || i < 0 || i >= len(idx) {
			return
		}
		row, local, over := s.rowAt(i, p.Y, len(idx))
		head := keyAt(row)
		if s.body != nil {
			s.body.reverse = row < i
			point := f32.Pt(p.X, local)
			if head != s.head || point != s.body.end.point {
				s.body.end = bodyPoint{point: point, pending: true}
			}
		}
		s.head = head
		if over != 0 {
			step := float32(0.4)
			if over < 0 {
				step = -step
			}
			v.list.ScrollBy(step)
		}
	}
	return func(i int) *rowHook {
		return &rowHook{sel: s, index: i, key: keyAt(i),
			selected: on && i >= lo && i <= hi, first: i == lo, last: i == hi,
			press: press, claim: claim, drag: drag, release: func() {
				s.dragging, s.pressed = false, false
				// The row's text took the focus when it was pressed. Give it
				// back to the message box so typing works; the selection
				// stays (see selectable) and Ctrl/Cmd+C still copies it.
				a.wantFocus = true
			}}
	}
}

// clearRowTexts drops character selections inside rows, so only one kind of
// selection is on screen at a time.
func (a *App) clearRowTexts() { a.clearRowTextsExcept("") }

func (a *App) clearRowTextsExcept(keep string) {
	for k, s := range a.selects {
		if k != keep && s.SelectionLen() > 0 {
			s.ClearSelection()
		}
	}
}

// layoutRow draws a row's columns, paints the line selection behind them and
// observes the pointer over the whole row. content gets the width of the
// gutter back through hook.gutter, measured from its first n pixels.
func (a *App) layoutRow(gtx layout.Context, hook *rowHook, w layout.Widget) layout.Dimensions {
	if hook == nil {
		return w(gtx)
	}
	// Read the pointer before the row is drawn: the message's text widget claims
	// a drag after a few pixels, and this handler has to be first to claim it.
	tag := a.click("row:" + hook.key) // only an identity for the handler
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch pe.Kind {
		case pointer.Press:
			if pe.Buttons.Contain(pointer.ButtonPrimary) {
				hook.sel.pressAt = pe.Position
				hook.press(hook.index, pe.Modifiers.Contain(key.ModShift))
			}
		case pointer.Drag:
			moved := pe.Position.Sub(hook.sel.pressAt)
			slop := float32(gtx.Dp(rowDragSlop))
			if hook.sel.pressed && pe.Source == pointer.Mouse && moved.X*moved.X+moved.Y*moved.Y > slop*slop {
				hook.claim(hook.index)
				gtx.Execute(pointer.GrabCmd{Tag: tag, ID: pe.PointerID})
			}
			hook.drag(hook.index, pe.Position)
			gtx.Execute(op.InvalidateCmd{})
		case pointer.Release, pointer.Cancel:
			if pe.Kind == pointer.Release && hook.sel.dragging {
				hook.drag(hook.index, pe.Position)
				gtx.Execute(op.InvalidateCmd{})
			}
			hook.release()
		}
	}

	macro := op.Record(gtx.Ops)
	dims := w(gtx)
	call := macro.Stop()
	hook.sel.drawn[hook.index] = rowSize{height: dims.Size.Y}

	if hook.selected && hook.sel.active && hook.sel.body == nil {
		fill(gtx, a.col.Selection, dims.Size)
	}
	call.Add(gtx.Ops)

	// The handler sits on top of the row and passes everything on, so text
	// selection and link chips underneath keep working.
	defer clip.Rect(image.Rectangle{Max: dims.Size}).Push(gtx.Ops).Pop()
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, tag)
	return dims
}

// selectedLines is the selected rows as they would be pasted.
func (a *App) selectedLines() string {
	n, b := a.currentBuffer()
	if n == nil {
		return ""
	}
	v := n.view(a.sel.name)
	s := v.rowSelection()
	idx := a.visibleEntries(v, b, n.Quiet(a.sel.name))
	lo, hi, ok := s.bounds(func(i int) string { return rowKey(b.Entries[idx[i]]) }, func(i int) int64 { return stampKey(b.Entries[idx[i]]) }, len(idx))
	if !ok {
		return ""
	}
	out := make([]string, 0, hi-lo+1)
	for i := lo; i <= hi; i++ {
		e := b.Entries[idx[i]]
		if s.body == nil {
			out = append(out, formatPlain(e, ""))
			continue
		}
		prefix := a.selectionPrefix(a.transcriptLine(e, ""), s.body.nickCols).text()
		runes := []rune(prefix + a.selectionBody(e))
		first, last := s.body.span(i == lo, i == hi, utf8.RuneCountInString(prefix), len(runes))
		out = append(out, strings.TrimRight(string(runes[first:last]), " "))
	}
	return strings.Join(out, "\n")
}

// hasRowSelection reports whether a drag or line selection is active in the buffer.
func (a *App) hasRowSelection() bool {
	n, _ := a.currentBuffer()
	return n != nil && n.view(a.sel.name).rowSelection().active
}

func (a *App) clearRowSelection() {
	if n, _ := a.currentBuffer(); n != nil {
		n.view(a.sel.name).rowSelection().clear()
		a.clearRowTexts()
	}
}

func (a *App) copyRowSelection(gtx layout.Context) {
	if text := a.selectedLines(); text != "" {
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(text))})
	}
}
