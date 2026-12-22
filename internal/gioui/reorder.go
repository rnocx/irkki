//go:build cgo && !ci

package gioui

import (
	"image"
	"math"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// bufDrag is a buffer row being dragged to a new place in its network.
type bufDrag struct {
	net          *network
	name         string
	from, count  int // the row's place among the network's listed buffers
	startY, curY float32
	rowH         float32
	active       bool // moved far enough to count as a drag, not a click
}

// dragSlop is how far, in dp, the pointer must travel before a press on a
// buffer row stops being a click and starts a drag.
const dragSlop = 6

// target is the place the row would land if dropped now.
func (d *bufDrag) target() int {
	if d.rowH <= 0 {
		return d.from
	}
	to := d.from + int(math.Round(float64((d.curY-d.startY)/d.rowH)))
	return max(0, min(d.count-1, to))
}

// dragRow lays out a buffer row and lets the pointer drag it up or down among
// the other buffers of its network. The handler passes events on, so a click
// without movement still selects the buffer. Dropping calls Network.Move,
// which saves the order the same way /move and the right-click menu do.
func (a *App) dragRow(gtx layout.Context, r sbRow, w layout.Widget) layout.Dimensions {
	tag := a.contextKey("drag:" + r.key)
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	call := m.Stop()
	d := a.drag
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
			if pe.Buttons.Contain(pointer.ButtonPrimary) && r.count > 1 {
				d = &bufDrag{net: r.net, name: r.name, from: r.pos, count: r.count, startY: pe.Position.Y, curY: pe.Position.Y, rowH: float32(dims.Size.Y)}
				a.drag = d
			}
		case pointer.Drag:
			if d != nil && d.name == r.name && d.net == r.net {
				d.curY = pe.Position.Y
				if abs32(d.curY-d.startY) > float32(gtx.Dp(dragSlop)) {
					d.active = true
				}
			}
		case pointer.Release:
			if d != nil && d.name == r.name && d.net == r.net {
				if d.active && d.target() != d.from {
					d.net.Move(d.name, d.target())
				}
				a.drag, d = nil, nil
			}
		case pointer.Cancel:
			if d != nil && d.name == r.name && d.net == r.net {
				a.drag, d = nil, nil
			}
		}
	}
	call.Add(gtx.Ops)
	if d != nil && d.active && d.net == r.net {
		if to := d.target(); to == r.pos && to != d.from {
			y := 0
			if to > d.from {
				y = dims.Size.Y - gtx.Dp(2)
			}
			bar := clip.Rect(image.Rect(gtx.Dp(8), y, dims.Size.X-gtx.Dp(8), y+gtx.Dp(2))).Push(gtx.Ops)
			paint.ColorOp{Color: a.col.Accent}.Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
			bar.Pop()
		}
	}
	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, tag)
	pass.Pop()
	area.Pop()
	return dims
}

func abs32(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}
