//go:build cgo && !ci

package gioui

import (
	"image"
	"math"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"

	"github.com/rnocx/irkki/internal/core"
)

// Side panel widths. The sidebar and nicklist can be dragged by the divider
// next to them; the widths are kept in dp, saved in [desktop] and never
// overwritten by the clamping a narrow window applies. Double-click a divider
// to restore the default.

const (
	panelMin       = 120 // dp
	panelMax       = 600
	dividerDp      = 6
	centerMin      = 280 // dp the transcript always keeps
	centerComfort  = 460 // dp it is given before the panels are squeezed
	defaultSidebar = 216
	defaultNicks   = 176
)

// panelWidths returns the widths, in dp, to draw the two panels at in a window
// total dp wide, given the widths asked for. The transcript gets at least
// centerMin, and up to centerComfort before the panels shrink; when even that
// is not possible both shrink in proportion, down to panelMin and then less,
// as in the Fyne client's panelLayout.
func panelWidths(total, left, right float32, hasL, hasR bool) (l, r float32) {
	gaps := float32(0)
	if hasL {
		l = left
		gaps += dividerDp
	}
	if hasR {
		r = right
		gaps += dividerDp
	}
	var minL, minR float32
	if hasL {
		minL = panelMin
	}
	if hasR {
		minR = panelMin
	}
	target := max(centerMin, min(centerComfort, max(centerMin, total-minL-minR-gaps)))
	avail := max(0, total-target-gaps)
	if l+r <= avail || l+r == 0 {
		return l, r
	}
	if avail < minL+minR {
		f := avail / (minL + minR)
		return minL * f, minR * f
	}
	extra := avail - minL - minR
	el, er := max(0, l-minL), max(0, r-minR)
	l, r = minL, minR
	if t := el + er; t > 0 {
		l += extra * el / t
		r += extra * er / t
	}
	return l, r
}

func clampPanel(w float32) float32 {
	if math.IsNaN(float64(w)) || w < panelMin {
		return panelMin
	}
	return min(w, panelMax)
}

// divider is a draggable strip between two panes.
type divider struct {
	dragging  bool
	hovered   bool
	originX   float32       // window x of the divider's left edge in the last frame, px
	pressAbs  float32       // window x of the press, px
	startW    float32       // the width when the press happened, dp
	lastPress time.Duration // time of the previous press, for double clicks
}

// layoutDivider draws a divider and applies drags to *width (dp). grow is +1
// for a panel on the left of its divider, which grows when the pointer moves
// right, and -1 for a panel on the right. A double click restores def. It
// reports a finished drag or reset so the caller can save the width.
//
// originX is the divider's left edge in window pixels this frame. Pointer
// positions arrive relative to where the divider was in the last frame, and the
// divider moves as the width changes, so they are turned into window
// coordinates with the previous origin and the width is set from the total
// travel since the press, not stepped by what each frame's offset happens to be.
func (a *App) layoutDivider(gtx layout.Context, d *divider, width *float32, originX int, grow, def float32) (layout.Dimensions, bool) {
	size := image.Pt(gtx.Dp(dividerDp), gtx.Constraints.Max.Y)
	done := false
	var lastX float32
	moved := false
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: d, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Enter | pointer.Leave | pointer.Cancel})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch pe.Kind {
		case pointer.Enter:
			d.hovered = true
		case pointer.Leave:
			d.hovered = false
		case pointer.Press:
			if !pe.Buttons.Contain(pointer.ButtonPrimary) {
				break
			}
			if d.lastPress != 0 && pe.Time-d.lastPress < 400*time.Millisecond {
				*width, done = def, true
				d.lastPress = 0
				break
			}
			d.lastPress = pe.Time
			d.dragging, d.pressAbs, d.startW = true, d.originX+pe.Position.X, *width
		case pointer.Drag:
			if d.dragging {
				lastX, moved = d.originX+pe.Position.X, true
			}
		case pointer.Release, pointer.Cancel:
			if d.dragging {
				d.dragging, done = false, true
			}
		}
	}
	if moved {
		*width = clampPanel(d.startW + grow*(lastX-d.pressAbs)/gtx.Metric.PxPerDp)
	}
	d.originX = float32(originX)
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, d)
	pointer.CursorColResize.Add(gtx.Ops)
	area.Pop()
	line := a.col.Border
	if d.hovered || d.dragging {
		line = a.col.Accent
	}
	fill(gtx, a.col.Bg, size)
	func() {
		defer clip.Rect{Min: image.Pt(size.X/2, 0), Max: image.Pt(size.X/2+max(1, gtx.Dp(1)), size.Y)}.Push(gtx.Ops).Pop()
		fill(gtx, line, size)
	}()
	return layout.Dimensions{Size: size}, done
}

// savePanels stores the panel widths in [desktop].
func (a *App) savePanels() {
	side, nick := int(a.sideW+.5), int(a.nickW+.5)
	if side == defaultSidebar {
		side = 0
	}
	if nick == defaultNicks {
		nick = 0
	}
	a.saveDesktop(func(d *core.DesktopSettings) { d.SidebarWidth, d.NicklistWidth = side, nick })
}
