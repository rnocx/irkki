//go:build cgo && !ci

package gioui

import (
	"image"
	"math"
	"strings"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"
	"golang.org/x/image/math/fixed"

	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/core"
)

// Resolve pointer positions during layout, when the final width (including
// any link chips) is known. Keep rune offsets across rewraps and scrolling.
type bodyPoint struct {
	point         f32.Point
	pending       bool
	offset, after int
}

type bodySelection struct {
	start, end bodyPoint
	reverse    bool
	nickCols   int
}

func (s *bodySelection) span(first, last bool, prefix, n int) (int, int) {
	start, end := s.start, s.end
	if first && last {
		if start.offset > end.offset || start.offset == end.offset && start.after > end.after {
			start, end = end, start
		}
	} else if s.reverse {
		start, end = end, start
	}
	lo, hi := max(0, prefix+start.offset), max(0, prefix+end.after)
	if !first {
		lo = 0
	}
	if !last {
		hi = n
	}
	return min(lo, n), min(hi, n)
}

func (a *App) selectionBody(e core.Entry) string {
	raw := splitEntry(e).Body
	if !a.plainChat && hasFormatting(raw) {
		return strings.ReplaceAll(appearance.Plain(raw), "\t", "    ")
	}
	return stripFormatting(raw)
}

// The prefix and its blank cells are shared by hit testing and copying.
// Coordinates are relative to the message, so both columns lie to its left.
type selectionPrefix struct {
	stamp, nick string
	gap         int
}

func (a *App) selectionPrefix(l line, cols int) selectionPrefix {
	nick := a.nickLabel(l, "")
	p := selectionPrefix{nick: nick, gap: max(0, cols-utf8.RuneCountInString(nick))}
	if !a.hideStamps {
		p.stamp = l.Time
		p.gap += max(0, timeCols-len(l.Time))
	}
	return p
}

func (p selectionPrefix) text() string {
	return p.stamp + strings.Repeat(" ", p.gap) + p.nick + "  "
}

func (b *bodyLayout) blanks(left, right, count, height int) {
	for i := range count {
		x := left + (right-left)*i/count
		next := left + (right-left)*(i+1)/count
		b.add(image.Rect(x, 0, next, height), 1, false)
	}
}

func (a *App) layoutSelectionPrefix(gtx layout.Context, b *bodyLayout, p selectionPrefix, gutter int) {
	left, right := gtx.Dp(6)-gutter, -gtx.Dp(14)
	gtx.Constraints.Min = image.Point{}
	gtx.Constraints.Max.X = max(1, gutter)
	height := gtx.Sp(unit.Sp(chatSize))
	if p.stamp != "" {
		b.label(gtx, oneLine(a.mono(chatSize, a.col.Fg, p.stamp)), image.Pt(left, 0))
		if n := len(b.clusters); n > 0 {
			left = b.clusters[n-1].rect.Max.X
			height = b.clusters[n-1].rect.Max.Y
		}
	}
	var nick bodyLayout
	nick.label(gtx, oneLine(a.mono(chatSize, a.col.Fg, p.nick)), image.Point{})
	width := 0
	for _, c := range nick.clusters {
		width = max(width, c.rect.Max.X)
	}
	origin := image.Pt(right-width, 0)
	b.blanks(left, origin.X, p.gap, height)
	for _, c := range nick.clusters {
		b.add(c.rect.Add(origin), c.end-c.start, c.rtl)
	}
	b.blanks(right, 0, 2, height)
	b.prefix = b.runes
}

type bodyCluster struct {
	rect       image.Rectangle
	start, end int
	rtl        bool
}
type bodyLayout struct {
	clusters []bodyCluster
	runes    int
	prefix   int
}

func (b *bodyLayout) add(rect image.Rectangle, count int, rtl bool) {
	b.clusters = append(b.clusters, bodyCluster{rect: rect, start: b.runes, end: b.runes + count, rtl: rtl})
	b.runes += count
}

// Use the label's shaped clusters so wrapping, combining marks, fallback
// fonts and right-to-left runs all use the same positions as the renderer.
func (b *bodyLayout) label(gtx layout.Context, l material.LabelStyle, origin image.Point) {
	l.Shaper.LayoutString(text.Parameters{
		Font: l.Font, PxPerEm: fixed.I(gtx.Sp(l.TextSize)), Locale: gtx.Locale,
		MinWidth: gtx.Constraints.Min.X, MaxWidth: gtx.Constraints.Max.X,
		MaxLines: l.MaxLines, WrapPolicy: l.WrapPolicy, Alignment: l.Alignment,
		LineHeight: fixed.I(gtx.Sp(l.LineHeight)), LineHeightScale: l.LineHeightScale,
	}, l.Text)
	var rect image.Rectangle
	for g, ok := l.Shaper.NextGlyph(); ok; g, ok = l.Shaper.NextGlyph() {
		x, y := g.X.Round(), int(g.Y)
		r := image.Rect(x, y-g.Ascent.Ceil(), (g.X + g.Advance).Round(), y+g.Descent.Ceil())
		if rect.Empty() {
			rect = r
		} else {
			rect = rect.Union(r)
		}
		if g.Flags&text.FlagClusterBreak != 0 {
			b.add(rect.Add(origin), int(g.Runes), g.Flags&text.FlagTowardOrigin != 0)
			rect = image.Rectangle{}
		}
	}
}

// Both endpoints include the cell under the pointer. The space after
// the last glyph is a boundary, so starting there never copies that glyph.
func (b *bodyLayout) hit(p image.Point) (int, int) {
	bestY, bestX := math.MaxInt, math.MaxInt
	var hit bodyCluster
	for _, c := range b.clusters {
		r := c.rect
		dy := max(0, r.Min.Y-p.Y, p.Y-r.Max.Y+1)
		dx := max(0, r.Min.X-p.X, p.X-r.Max.X+1)
		if dy > bestY || dy == bestY && dx >= bestX {
			continue
		}
		bestY, bestX = dy, dx
		hit = c
	}
	if p.X < hit.rect.Min.X {
		if hit.rtl {
			return hit.end, hit.end
		}
		return hit.start, hit.start
	}
	if p.X >= hit.rect.Max.X {
		if hit.rtl {
			return hit.start, hit.start
		}
		return hit.end, hit.end
	}
	return hit.start, hit.end
}

func (a *App) paintBodySelection(gtx layout.Context, h *rowHook, b *bodyLayout, top int) {
	s := h.sel.body
	resolve := func(p *bodyPoint) {
		if p.pending {
			p.offset, p.after = b.hit(p.point.Round().Sub(image.Pt(h.gutter, top)))
			// Keep message offsets stable if a longer nickname widens the gutter.
			p.offset -= b.prefix
			p.after -= b.prefix
			p.pending = false
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	if h.key == h.sel.anchor {
		resolve(&s.start)
	}
	if h.key == h.sel.head {
		resolve(&s.end)
	}
	if !h.selected {
		return
	}
	lo, hi := s.span(h.first, h.last, b.prefix, b.runes)
	tint := a.col.Accent
	tint.A = 88
	var run image.Rectangle
	flush := func() {
		if !run.Empty() {
			paint.FillShape(gtx.Ops, tint, clip.Rect(run).Op())
		}
	}
	for _, c := range b.clusters {
		if c.start >= hi {
			break
		}
		if c.end <= lo {
			continue
		}
		r := c.rect
		if run.Max.X == r.Min.X && run.Min.Y == r.Min.Y && run.Max.Y == r.Max.Y {
			run.Max.X = r.Max.X
		} else {
			flush()
			run = r
		}
	}
	flush()
}
