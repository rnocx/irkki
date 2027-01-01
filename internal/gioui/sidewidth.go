//go:build cgo && !ci

package gioui

import (
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

// Larger text makes every dp larger, so the same window holds fewer of them
// and panelWidths squeezes the panels to keep the transcript comfortable. The
// sidebar is not squeezed below the width its names take while the transcript
// still has its minimum: a name is cut only when it really does not fit.

// nameWidth is a measured label of the sidebar.
type nameWidth struct {
	text string
	size float32 // in sp
	bold bool
	px   float32 // pixels per sp it was measured at
}

// textWidth is the width of one line of interface text, in pixels.
func (a *App) textWidth(gtx layout.Context, size float32, bold bool, s string) int {
	key := nameWidth{s, size, bold, gtx.Metric.PxPerSp}
	if w, ok := a.nameWidths[key]; ok {
		return w
	}
	if a.nameWidths == nil || len(a.nameWidths) > 4096 {
		a.nameWidths = map[nameWidth]int{}
	}
	l := a.sans(size, a.col.Fg, s)
	if bold {
		l = a.bold(size, a.col.Fg, s)
	}
	gtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	m := op.Record(gtx.Ops)
	d := oneLine(l).Layout(gtx)
	m.Stop()
	a.nameWidths[key] = d.Size.X
	return d.Size.X
}

// sidebarNeed is the width in dp at which no row of the sidebar is cut short.
// It reserves room for a badge on every buffer, so it does not move as
// messages arrive.
func (a *App) sidebarNeed(gtx layout.Context) float32 {
	need := 0
	for _, r := range a.sidebarRows() {
		text, indent, extra := r.name, unit.Dp(22), unit.Dp(28) // a badge
		switch {
		case r.empty:
			continue
		case r.catchup:
			text, indent = "Catch up", 10
		case r.saved:
			text, indent = "Saved", 10
		case r.help:
			text, indent = "Help", 10
		case r.window != "":
			w := a.windowByKey(r.window)
			if w == nil {
				continue
			}
			text, indent = w.title+" · "+w.script, 10
		case r.mentions:
			text, indent = "Mentions", 10
		case r.header:
			text, indent = a.netLabel(r.net), 10
			if r.net.Parent != nil {
				text = strings.TrimPrefix(text, r.net.Parent.Label()+" / ")
				if a.nested(r.net) {
					indent = 22
				}
			}
			// The arrow and the status dot.
			indent += 6 + 7 + 8
			extra += unit.Dp(float32(a.textWidth(gtx, 12, false, "▾")) / gtx.Metric.PxPerDp)
		default:
			if r.loose {
				text, indent = "Irkki @ "+r.net.Label(), 10
			} else if a.nested(r.net) {
				indent = 34
			}
			if _, ok := notifyIndicators[r.notify]; ok {
				extra += notifyIndicatorWidth
			}
			if a.bufferLock(r.net, r.name) != "" {
				extra += 6 + 13 + 4
			}
		}
		// The list's own inset, the row's right inset and the border.
		w := a.textWidth(gtx, 14, true, text) + gtx.Dp(indent+extra+6+6+8+1)
		need = max(need, w)
	}
	need += gtx.Dp(material.List(a.th, &a.sidebar).Width())
	return float32(need+1) / gtx.Metric.PxPerDp
}

// fitSidebar widens a squeezed sidebar towards need, taking from the
// transcript down to its minimum and then from the nicklist.
func fitSidebar(total, l, r, asked, need float32, hasR bool) (float32, float32) {
	want := min(asked, need)
	if l >= want {
		return l, r
	}
	gaps := float32(dividerDp)
	if hasR {
		gaps += dividerDp
	}
	l += min(want-l, max(0, total-l-r-gaps-centerMin))
	if hasR && l < want {
		give := min(want-l, max(0, r-panelMin))
		give = min(give, max(0, give+total-l-r-gaps-centerMin))
		l, r = l+give, r-give
	}
	return l, r
}
