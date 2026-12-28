//go:build cgo && !ci

package gioui

import (
	"image"
	"image/color"
	"strings"
	"unicode"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/rnocx/irkki/internal/appearance"
)

// IRC text formatting: mIRC colours (^C), hex colours (^D), bold (^B), italic
// (^]), underline (^_), strike-through (^^), reverse (^V) and reset (^O). The
// parser is the shared internal/appearance one, so the terminal and desktop
// clients agree on what a code means.
//
// Gio's selectable label has a single style, so a line that carries codes is
// laid out word by word instead. The bundled monospace fonts ship Regular
// only, so bold is drawn by striking each word twice a pixel apart and italic
// by shearing it; both keep the font the user chose. Selection uses the same word positions.

const formatChunk = 24 // runes per laid-out piece, so a long URL still wraps

// hasFormatting reports whether text carries codes worth drawing. Control
// code 0x11 (monospace) changes nothing here, since everything is monospace.
func hasFormatting(s string) bool {
	return strings.ContainsAny(s, "\x02\x03\x04\x0f\x16\x1b\x1d\x1e\x1f")
}

// palette is the current theme as an appearance.Palette, which the shared
// colour lookup wants.
func (a *App) palette() appearance.Palette {
	return a.col.source
}

// styledPiece is a run of text with one style, ready to lay out.
type styledPiece struct {
	text   string
	fg, bg color.NRGBA
	hasBG  bool
	style  appearance.Style
}

// formatPieces turns text with codes into pieces: words with the whitespace
// that follows them, cut so none is longer than formatChunk runes.
func (a *App) formatPieces(text string, base color.NRGBA) []styledPiece {
	return a.spanPieces(appearance.Parse(text), base, false)
}

func (a *App) spanPieces(spans []appearance.Span, base color.NRGBA, art bool) []styledPiece {
	pal := a.palette()
	if art {
		pal.ANSI = artANSI
	}
	pick := func(spec string, fallback color.NRGBA) (color.NRGBA, bool) {
		if spec == "" {
			return fallback, false
		}
		c := appearance.Color(spec, fallback, pal)
		n, ok := c.(color.NRGBA)
		if !ok {
			return fallback, false
		}
		return n, true
	}
	var out []styledPiece
	for _, span := range spans {
		st := span.Style
		fg, _ := pick(st.FG, base)
		bg, hasBG := pick(st.BG, a.col.Bg)
		if st.Reverse {
			// Swap what the text looks like with what is behind it; either
			// may be the theme default.
			fg, bg, hasBG = bg, fg, true
		}
		if art {
			// Equal foreground and background colours are intentional in IRC art.
			out = append(out, styledPiece{text: strings.ReplaceAll(span.Text, "\t", "    "), fg: fg, bg: bg, hasBG: hasBG, style: st})
			continue
		}
		if hasBG {
			// Keep text legible on whatever background the sender chose.
			if appearance.Contrast(fg, bg) < 3 {
				fg = a.col.Bg
				if appearance.Contrast(fg, bg) < appearance.Contrast(a.col.Fg, bg) {
					fg = a.col.Fg
				}
			}
		} else {
			fg = appearance.Readable(fg, pal)
		}
		for _, w := range splitWords(span.Text) {
			rs := []rune(w)
			for len(rs) > 0 {
				n := min(len(rs), formatChunk)
				out = append(out, styledPiece{text: string(rs[:n]), fg: fg, bg: bg, hasBG: hasBG, style: st})
				rs = rs[n:]
			}
		}
	}
	return out
}

// splitWords cuts s after each run of whitespace, so a piece is a word plus
// the space behind it. Tabs become four spaces.
func splitWords(s string) []string {
	s = strings.ReplaceAll(s, "\t", "    ")
	var out []string
	start, inSpace := 0, false
	for i, r := range s {
		sp := unicode.IsSpace(r)
		if inSpace && !sp {
			out = append(out, s[start:i])
			start = i
		}
		inSpace = sp
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

// formattedText lays text with IRC codes out as wrapped, styled words.
func (a *App) formattedText(text string, base color.NRGBA) layout.Widget {
	return a.formattedBody(text, base, nil)
}

func (a *App) formattedBody(text string, base color.NRGBA, b *bodyLayout) layout.Widget {
	pieces := a.formatPieces(text, base)
	return func(gtx layout.Context) layout.Dimensions {
		items := make([]layout.Widget, len(pieces))
		for i, p := range pieces {
			p := p
			items[i] = func(gtx layout.Context) layout.Dimensions { return a.styledWord(gtx, p) }
		}
		if b == nil {
			return flow(gtx, items)
		}
		gtx.Constraints.Min = image.Point{}
		return flowPositions(gtx, items, func(i int, at image.Point) {
			l := a.mono(chatSize, base, pieces[i].text)
			l.MaxLines = 1
			b.label(gtx, l, at)
		})
	}
}

func (a *App) styledWord(gtx layout.Context, p styledPiece) layout.Dimensions {
	lbl := a.mono(chatSize, p.fg, p.text)
	lbl.MaxLines = 1
	m := op.Record(gtx.Ops)
	dims := lbl.Layout(gtx)
	call := m.Stop()
	size := dims.Size
	// Dimensions.Baseline counts up from the bottom edge.
	baseY := size.Y - dims.Baseline
	if p.hasBG {
		fill(gtx, p.bg, size)
	}
	draw := func() {
		if p.style.Italic {
			// Lean the glyphs about the baseline, to the right.
			defer op.Affine(f32.Affine2D{}.Shear(f32.Pt(0, float32(baseY)), -0.2, 0)).Push(gtx.Ops).Pop()
		}
		call.Add(gtx.Ops)
		if p.style.Bold {
			defer op.Offset(image.Pt(max(1, gtx.Dp(0.6)), 0)).Push(gtx.Ops).Pop()
			call.Add(gtx.Ops)
		}
	}
	draw()
	line := func(y int) {
		th := max(1, gtx.Dp(1))
		defer clip.Rect{Min: image.Pt(0, y), Max: image.Pt(size.X, y+th)}.Push(gtx.Ops).Pop()
		paint.ColorOp{Color: p.fg}.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
	}
	if p.style.Underline {
		line(min(baseY+gtx.Dp(2), size.Y-1))
	}
	if p.style.Strike {
		line(baseY - size.Y/4)
	}
	return layout.Dimensions{Size: size, Baseline: dims.Baseline}
}
