//go:build cgo && !ci

package gioui

import (
	"image"
	"image/color"
	"strconv"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/rnocx/irkki/internal/appearance"
)

// Mono glyphs are 0.6em wide in every bundled face.
const monoAdvance = 0.6

func (a *App) sans(size float32, c color.NRGBA, s string) material.LabelStyle {
	l := material.Label(a.th, unit.Sp(size), s)
	l.Color = c
	l.Font.Typeface = a.stack("Go")
	return l
}

func (a *App) bold(size float32, c color.NRGBA, s string) material.LabelStyle {
	l := a.sans(size, c, s)
	l.Font.Weight = font.Bold
	return l
}

func (a *App) mono(size float32, c color.NRGBA, s string) material.LabelStyle {
	l := material.Label(a.th, unit.Sp(size), s)
	l.Color = c
	l.Font.Typeface = a.stack(monoTypeface)
	return l
}

func oneLine(l material.LabelStyle) material.LabelStyle {
	l.MaxLines = 1
	l.Alignment = text.Start
	return l
}

// fill paints a rectangle of the given size.
func fill(gtx layout.Context, c color.NRGBA, size image.Point) {
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	paint.ColorOp{Color: c}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

func fillRound(gtx layout.Context, c color.NRGBA, size image.Point, radius int) {
	defer clip.UniformRRect(image.Rectangle{Max: size}, radius).Push(gtx.Ops).Pop()
	paint.ColorOp{Color: c}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

func strokeRound(gtx layout.Context, c color.NRGBA, size image.Point, radius, width int) {
	rr := clip.UniformRRect(image.Rectangle{Max: size}, radius)
	paint.FillShape(gtx.Ops, c, clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(width)}.Op())
}

// background draws w on top of a rounded fill sized to it.
func background(gtx layout.Context, c color.NRGBA, radius unit.Dp, w layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	call := m.Stop()
	fillRound(gtx, c, dims.Size, gtx.Dp(radius))
	call.Add(gtx.Ops)
	return dims
}

// markedRow paints a leading bar in the row's existing padding so choosing
// a channel or highlighting a message never moves its text.
func markedRow(gtx layout.Context, bg, mark color.NRGBA, radius unit.Dp, w layout.Widget) layout.Dimensions {
	d := background(gtx, bg, radius, w)
	pad := gtx.Dp(3)
	if d.Size.Y > 2*pad {
		defer op.Offset(image.Pt(0, pad)).Push(gtx.Ops).Pop()
		fillRound(gtx, mark, image.Pt(gtx.Dp(3), d.Size.Y-2*pad), gtx.Dp(1))
	}
	return d
}

// fixedWidth lays w out in exactly px pixels of width.
func fixedWidth(gtx layout.Context, px int, w layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.X, gtx.Constraints.Max.X = px, px
	return w(gtx)
}

func monoWidth(gtx layout.Context, size float32, cols int) int {
	return gtx.Sp(unit.Sp(float32(cols) * monoAdvance * size))
}

// hline draws a 1px rule across the available width.
func hline(gtx layout.Context, c color.NRGBA) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, 1)
	fill(gtx, c, size)
	return layout.Dimensions{Size: size}
}

func vline(gtx layout.Context, c color.NRGBA) layout.Dimensions {
	size := image.Pt(1, gtx.Constraints.Max.Y)
	fill(gtx, c, size)
	return layout.Dimensions{Size: size}
}

func spacer(w, h unit.Dp) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(gtx.Dp(w), gtx.Dp(h))}
	}
}

func inset(l, t, r, b unit.Dp, w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: l, Top: t, Right: r, Bottom: b}.Layout(gtx, w)
	}
}

// badge draws a count pill.
func (a *App) badge(gtx layout.Context, n int, mention bool) layout.Dimensions {
	bg, fg := a.col.Badge, a.col.BadgeFg
	if mention {
		bg, fg = a.col.Mention, a.col.Bg
	}
	s := strconv.Itoa(n)
	if n > 99 {
		s = "99+"
	}
	return background(gtx, bg, 9, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 7, Right: 7, Top: 1, Bottom: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return oneLine(a.bold(11, fg, s)).Layout(gtx)
		})
	})
}

// swatch paints a small preview of a palette: its background with the accent
// and a few ANSI colours on top.
func swatch(gtx layout.Context, p appearance.Palette) layout.Dimensions {
	size := image.Pt(gtx.Dp(54), gtx.Dp(18))
	fillRound(gtx, p.Background, size, gtx.Dp(4))
	strokeRound(gtx, p.ANSI[8], size, gtx.Dp(4), 1)
	for i, c := range []color.NRGBA{p.Accent, p.ANSI[1], p.ANSI[2], p.ANSI[4]} {
		x := gtx.Dp(5) + i*gtx.Dp(12)
		func() {
			defer op.Offset(image.Pt(x, gtx.Dp(5))).Push(gtx.Ops).Pop()
			fillRound(gtx, c, image.Pt(gtx.Dp(8), gtx.Dp(8)), gtx.Dp(4))
		}()
	}
	return layout.Dimensions{Size: size}
}

func itoa(n int) string { return strconv.Itoa(n) }

// rightAlign puts w at the right edge of the available width.
func rightAlign(gtx layout.Context, w layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.E.Layout(gtx, w)
}

// flow lays widgets out left to right and wraps to a new line when the next
// one would not fit.
func flow(gtx layout.Context, items []layout.Widget) layout.Dimensions {
	return flowPositions(gtx, items, nil)
}

func flowPositions(gtx layout.Context, items []layout.Widget, placed func(int, image.Point)) layout.Dimensions {
	maxW := gtx.Constraints.Max.X
	x, y, lineH, width := 0, 0, 0, 0
	for i, it := range items {
		m := op.Record(gtx.Ops)
		cgtx := gtx
		cgtx.Constraints.Min = image.Point{}
		dims := it(cgtx)
		call := m.Stop()
		if x > 0 && x+dims.Size.X > maxW {
			x, y, lineH = 0, y+lineH, 0
		}
		if placed != nil {
			placed(i, image.Pt(x, y))
		}
		st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		st.Pop()
		x += dims.Size.X
		if dims.Size.Y > lineH {
			lineH = dims.Size.Y
		}
		if x > width {
			width = x
		}
	}
	return layout.Dimensions{Size: image.Pt(width, y+lineH)}
}

// headBodyFoot stacks a fixed header and footer around a scrolling body that
// takes whatever height is left, so the buttons never fall off a short window.
func (a *App) headBodyFoot(gtx layout.Context, header, body, footer []layout.Widget, list *widget.List) layout.Dimensions {
	col := func(gtx layout.Context, items []layout.Widget) layout.Dimensions {
		children := make([]layout.FlexChild, len(items))
		for i, it := range items {
			children[i] = layout.Rigid(it)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	rec := func(gtx layout.Context, items []layout.Widget) (op.CallOp, layout.Dimensions) {
		m := op.Record(gtx.Ops)
		d := col(gtx, items)
		return m.Stop(), d
	}
	// The header and footer are drawn first, to measure them; Tab still goes
	// header, body, footer.
	var hc, fc op.CallOp
	var hd, fd layout.Dimensions
	headStops := a.capture(func() { hc, hd = rec(gtx, header) })
	footStops := a.capture(func() { fc, fd = rec(gtx, footer) })
	bgtx := gtx
	bgtx.Constraints.Min = image.Point{}
	bgtx.Constraints.Max.Y = max(gtx.Constraints.Max.Y-hd.Size.Y-fd.Size.Y, 60)
	list.Axis = layout.Vertical
	bm := op.Record(gtx.Ops)
	var bd layout.Dimensions
	bodyStops := a.capture(func() {
		bd = a.list(bgtx, list, len(body), func(gtx layout.Context, i int) layout.Dimensions { return body[i](gtx) })
	})
	bc := bm.Stop()
	a.addStops(headStops)
	a.addStops(bodyStops)
	a.addStops(footStops)
	hc.Add(gtx.Ops)
	st := op.Offset(image.Pt(0, hd.Size.Y)).Push(gtx.Ops)
	bc.Add(gtx.Ops)
	st.Pop()
	st = op.Offset(image.Pt(0, hd.Size.Y+bd.Size.Y)).Push(gtx.Ops)
	fc.Add(gtx.Ops)
	st.Pop()
	w := max(hd.Size.X, bd.Size.X, fd.Size.X)
	return layout.Dimensions{Size: image.Pt(w, hd.Size.Y+bd.Size.Y+fd.Size.Y)}
}
func (a *App) formRow(label string, w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return fixedWidth(gtx, gtx.Dp(150), a.sans(13, a.col.Fg, label).Layout)
				}),
				layout.Flexed(1, w),
			)
		})
	}
}

func (a *App) field(e *widget.Editor, hint string) layout.Widget {
	return a.textField(e, hint, 0)
}

// Keep the field edge visible against both the dialog and its inset cards.
func (c colors) fieldBorder() color.NRGBA {
	return toward(c.Bg, c.Muted, c.Dialog, 3)
}

func (a *App) textField(e *widget.Editor, hint string, height unit.Dp) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if gtx.Enabled() {
			a.stop(e)
		}
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		if height > 0 {
			gtx.Constraints.Min.Y = min(gtx.Dp(height), gtx.Constraints.Max.Y)
		}
		border := widget.Border{Color: a.col.fieldBorder(), CornerRadius: 7, Width: 1}
		if gtx.Focused(e) {
			border.Color, border.Width = a.col.Accent, 2
		}
		return background(gtx, a.col.Bg, 7, func(gtx layout.Context) layout.Dimensions {
			return border.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 10, Right: 10, Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					ed := a.editorStyle(e, hint, 14)
					return ed.Layout(gtx)
				})
			})
		})
	}
}

// editorStyle also supplies the text colours for both composer layouts.
func (a *App) editorStyle(e *widget.Editor, hint string, size unit.Sp) material.EditorStyle {
	ed := material.Editor(a.th, e, hint)
	ed.Font.Typeface = a.stack(monoTypeface)
	ed.TextSize = size
	ed.Color, ed.HintColor, ed.SelectionColor = a.col.Fg, a.col.Secondary, a.col.Selection
	return ed
}

func (a *App) check(b *widget.Bool, label string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		cb := material.CheckBox(a.th, b, label)
		cb.Color = a.col.Fg
		cb.IconColor = a.col.Accent
		cb.TextSize = 13
		cb.Font.Typeface = a.stack("Go")
		if gtx.Enabled() {
			a.stop(b)
		}
		d := layout.Inset{Right: 6}.Layout(gtx, cb.Layout)
		a.focusRing(gtx, b, d.Size, 8)
		return d
	}
}
