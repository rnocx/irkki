//go:build cgo && !ci

package gioui

import (
	"image"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/rnocx/irkki/internal/otr"
)

// Tooltips name the controls that are only a picture. A widget under the
// pointer offers its words while it is drawn; after tipDelay they are shown
// by the pointer, until it leaves or presses.

const tipDelay = 500 * time.Millisecond

type tipState struct {
	tag       any
	text      string
	since     time.Time
	offered   bool // by a widget drawn in this frame
	dismissed bool // pressed: stay away until the pointer has left
}

// offer says the pointer is over the thing tag identifies.
func (t *tipState) offer(tag any, text string, now time.Time) {
	if t.tag != tag {
		t.tag, t.since, t.dismissed = tag, now, false
	}
	t.text, t.offered = text, true
}

func (t *tipState) dismiss() { t.dismissed = true }

// end closes a frame: the words to show now, or when to look again. Both are
// empty when there is nothing under the pointer.
func (t *tipState) end(now time.Time) (show string, wake time.Time) {
	if !t.offered {
		*t = tipState{}
		return "", time.Time{}
	}
	t.offered = false
	switch due := t.since.Add(tipDelay); {
	case t.dismissed:
		return "", time.Time{}
	case now.Before(due):
		return "", due
	}
	return t.text, time.Time{}
}

// tooltip offers text for a widget that is hovered.
func (a *App) tooltip(gtx layout.Context, tag any, hovered bool, text string) {
	if hovered && gtx.Enabled() {
		a.tip.offer(tag, text, gtx.Now)
	}
}

// tipKey identifies a picture that is not a button.
type tipKey string

// hoverState is the pointer over a picture, as of the last frame it was drawn.
type hoverState struct {
	over  bool
	drawn int
}

// pruneHovered forgets pictures that left the screen: they get no Leave.
func (a *App) pruneHovered() {
	for tag, h := range a.hovered {
		if h.drawn != a.frameNo {
			delete(a.hovered, tag)
		}
	}
	a.frameNo++
}

// tipPadlock is a padlock that says what it means when pointed at. Presses go
// through it to what is below.
func (a *App) tipPadlock(gtx layout.Context, tag tipKey, l otr.Lock, size unit.Dp) layout.Dimensions {
	return a.tipPicture(gtx, tag, padlockTip(l), a.padlock(gtx, l, size))
}

func (a *App) tipPicture(gtx layout.Context, tag tipKey, text string, d layout.Dimensions) layout.Dimensions {
	h := a.hovered[tag]
	if h == nil {
		h = &hoverState{}
		a.hovered[tag] = h
	}
	h.drawn = a.frameNo
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Enter | pointer.Leave | pointer.Cancel})
		if !ok {
			break
		}
		if pe, ok := ev.(pointer.Event); ok {
			h.over = pe.Kind == pointer.Enter
		}
	}
	area := clip.Rect{Max: d.Size}.Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, tag)
	pass.Pop()
	area.Pop()
	a.tooltip(gtx, tag, h.over, text)
	return d
}

// padlockTip is padlockWords as a sentence of its own.
func padlockTip(l otr.Lock) string {
	switch l {
	case otr.LockVerified:
		return "Encrypted, verified"
	case otr.LockUnverified:
		return "Encrypted, not verified"
	}
	return "Not encrypted"
}

// tipAt places a box of size by the pointer, inside a window of bounds: under
// it where there is room, else over it.
func tipAt(mouse, size, bounds image.Point, gap, edge int) image.Point {
	at := image.Pt(mouse.X-size.X/2, mouse.Y+gap)
	if at.Y+size.Y > bounds.Y-edge {
		at.Y = mouse.Y - gap/2 - size.Y
	}
	at.X = max(edge, min(at.X, bounds.X-size.X-edge))
	at.Y = max(edge, min(at.Y, bounds.Y-size.Y-edge))
	return at
}

// layoutTooltip draws the tooltip that is due, over everything else.
func (a *App) layoutTooltip(gtx layout.Context) {
	text, wake := a.tip.end(gtx.Now)
	if !wake.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: wake})
	}
	if text == "" {
		return
	}
	bounds := gtx.Constraints.Max
	tgtx := gtx
	tgtx.Constraints = layout.Constraints{Max: image.Pt(min(gtx.Dp(320), bounds.X), bounds.Y)}
	m := op.Record(gtx.Ops)
	d := layout.Inset{Left: 9, Right: 9, Top: 5, Bottom: 5}.Layout(tgtx, a.sans(12, a.col.Fg, text).Layout)
	call := m.Stop()
	defer op.Offset(tipAt(a.mouse, d.Size, bounds, gtx.Dp(22), gtx.Dp(4))).Push(gtx.Ops).Pop()
	fillRound(gtx, mix(a.col.Bg, a.col.Fg, .12), d.Size, gtx.Dp(6))
	strokeRound(gtx, mix(a.col.Bg, a.col.Fg, .35), d.Size, gtx.Dp(6), max(1, gtx.Dp(1)))
	call.Add(gtx.Ops)
}
