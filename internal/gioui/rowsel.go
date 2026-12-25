//go:build cgo && !ci

package gioui

import (
	"image"
	"io"
	"strings"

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

// Whole-line selection across rows.
//
// Every transcript row is its own widget.Selectable, which selects characters
// inside one row and grabs the pointer as soon as a drag starts. Gio offers no
// way to continue that drag into the next row, so characters stay a per-row
// affair and lines get a second mechanism of their own:
//
//   - press anywhere on a row, time, nick or message, and drag,
//   - or click one row and Shift+click another (anywhere in the row),
//
// select whole lines. A drag that starts on the message would otherwise be
// taken over by that row's text widget, which only reaches its own characters
// and so could never pick up the time and nick when dragged leftwards, so the
// row handler claims the pointer once it has moved past rowDragSlop. A smaller
// wobble is still a click, so links and preview chips keep it. Ctrl/Cmd+C then
// copies them as "HH:MM:SS <nick> text" lines, and Escape or a plain click in a row clears them. The per-row link
// chips and character selection keep working because the handler below only
// observes the pointer (pointer.PassOp) and never takes it.

// rowDragSlop is how far a press has to travel to count as a drag. It equals
// Gio's own touch slop, and since this handler reads the events first, it
// claims a drag before the row's text widget can.
const rowDragSlop = unit.Dp(3)

// rowSel is the line selection of one buffer, kept as entry keys so it
// survives new lines and history loading above the view.
type rowSel struct {
	anchor, head string
	active       bool
	dragging     bool
	bodyPress    bool        // the primary button went down on a message, not yet dragged
	pressAt      f32.Point   // where it went down, in the pressed row
	heights      map[int]int // visible index -> height, as drawn last frame
	drawn        map[int]int // being filled in this frame
}

func (s *rowSel) clear() {
	s.anchor, s.head, s.active, s.dragging, s.bodyPress = "", "", false, false, false
}

// rowHook ties one drawn row to the selection of its buffer.
type rowHook struct {
	sel      *rowSel
	index    int // position among the visible rows
	key      string
	selected bool
	gutter   int // width in pixels of the time and nick columns
	press    func(i int, shift bool, inGutter bool)
	claim    func(i int) // a drag began on the message: turn it into a line selection
	drag     func(i int, y float32)
	release  func()
}

// rowSelection returns the buffer's selection state.
func (v *bufView) rowSelection() *rowSel {
	if v.rows == nil {
		v.rows = &rowSel{heights: map[int]int{}, drawn: map[int]int{}}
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

// rowAt maps a vertical offset from the top of row i to the row there, using
// the heights drawn last frame. over reports how far the pointer is past the
// known rows (negative above, positive below), so the caller can scroll.
func (s *rowSel) rowAt(i int, y float32, n int) (row int, over float32) {
	row = i
	h := func(r int) float32 { return float32(max(s.heights[r], 1)) }
	if y < 0 {
		for y < 0 {
			if row == 0 {
				return 0, y
			}
			if _, known := s.heights[row-1]; !known {
				return row, y
			}
			row--
			y += h(row)
		}
		return row, 0
	}
	y -= h(row)
	for y >= 0 {
		if row+1 >= n {
			return row, y
		}
		if _, known := s.heights[row+1]; !known {
			return row, y
		}
		row++
		y -= h(row)
	}
	return row, 0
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
	press := func(i int, shift, inGutter bool) {
		k := keyAt(i)
		switch {
		case shift && s.anchor != "":
			s.head, s.active = k, true
		case inGutter:
			s.anchor, s.head, s.active, s.dragging = k, k, true, true
		default:
			s.clear()
			s.bodyPress = true
			s.anchor = k             // a later Shift+click extends from here
			a.clearRowTextsExcept(k) // the pressed row's own selection is its business
			return
		}
		a.clearRowTexts()
	}
	claim := func(i int) {
		k := keyAt(i)
		s.anchor, s.head, s.active, s.dragging, s.bodyPress = k, k, true, true, false
		a.clearRowTexts()
	}
	drag := func(i int, y float32) {
		if !s.dragging || i < 0 || i >= len(idx) {
			return
		}
		row, over := s.rowAt(i, y, len(idx))
		s.head = keyAt(row)
		if over != 0 {
			step := float32(0.4)
			if over < 0 {
				step = -step
			}
			v.list.ScrollBy(step)
		}
	}
	return func(i int) *rowHook {
		return &rowHook{sel: s, index: i, key: keyAt(i), selected: on && i >= lo && i <= hi,
			press: press, claim: claim, drag: drag, release: func() {
				s.dragging, s.bodyPress = false, false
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
				hook.press(hook.index, pe.Modifiers.Contain(key.ModShift), int(pe.Position.X) < hook.gutter)
			}
		case pointer.Drag:
			moved := pe.Position.Sub(hook.sel.pressAt)
			slop := float32(gtx.Dp(rowDragSlop))
			if hook.sel.bodyPress && pe.Source == pointer.Mouse && moved.X*moved.X+moved.Y*moved.Y > slop*slop {
				hook.claim(hook.index)
				gtx.Execute(pointer.GrabCmd{Tag: tag, ID: pe.PointerID})
			}
			hook.drag(hook.index, pe.Position.Y)
			gtx.Execute(op.InvalidateCmd{})
		case pointer.Release, pointer.Cancel:
			hook.release()
		}
	}

	macro := op.Record(gtx.Ops)
	dims := w(gtx)
	call := macro.Stop()
	hook.sel.drawn[hook.index] = dims.Size.Y

	if hook.selected {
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
		out = append(out, formatPlain(b.Entries[idx[i]], ""))
	}
	return strings.Join(out, "\n")
}

// hasRowSelection reports whether whole lines are selected in the buffer.
func (a *App) hasRowSelection() bool {
	n, _ := a.currentBuffer()
	return n != nil && n.view(a.sel.name).rowSelection().active
}

func (a *App) clearRowSelection() {
	if n, _ := a.currentBuffer(); n != nil {
		n.view(a.sel.name).rowSelection().clear()
	}
}

func (a *App) copyRowSelection(gtx layout.Context) {
	if text := a.selectedLines(); text != "" {
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(text))})
	}
}
