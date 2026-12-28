//go:build cgo && !ci

package gioui

import (
	"image"
	"image/color"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/text"
	"golang.org/x/image/math/fixed"

	"github.com/rnocx/irkki/internal/appearance"
)

// The first 16 IRC colours normally follow the desktop theme. In pictures
// they encode pixels: keep distinct reds, cyans and true black even when
// the theme uses the same pastel for normal and bright colours. The slots
// here are in the ANSI order used by appearance.Color.
var artANSI = [16]color.NRGBA{
	{0, 0, 0, 255}, {127, 0, 0, 255}, {0, 147, 0, 255}, {252, 127, 0, 255},
	{0, 0, 127, 255}, {156, 0, 156, 255}, {0, 147, 147, 255}, {210, 210, 210, 255},
	{127, 127, 127, 255}, {255, 0, 0, 255}, {0, 252, 0, 255}, {255, 255, 0, 255},
	{0, 0, 252, 255}, {255, 0, 255, 255}, {0, 255, 255, 255}, {255, 255, 255, 255},
}

// artPieces accepts mixed rows: a title, signature or punctuation can
// occupy a few cells of a picture. Count actual painted cells after parsing
// so colour numbers and escape sequences never count as visible text.
func (a *App) artPieces(body, raw string, base color.NRGBA, rich bool) []styledPiece {
	var spans []appearance.Span
	if rich {
		spans = appearance.Parse(raw)
	} else {
		if strings.IndexFunc(body, graphicRune) < 0 {
			return nil
		}
		spans = []appearance.Span{{Text: body}}
	}
	pixels, other, backgrounds := 0, 0, 0
	for _, s := range spans {
		bg := s.Style.BG != "" || s.Style.Reverse
		if bg {
			backgrounds++
		}
		for _, r := range s.Text {
			switch {
			case graphicRune(r):
				pixels++
			case r == ' ' || r == '\t' || r == '\u00a0':
				if bg {
					pixels++
				}
			case r == '-' || r == '\u200b' || r == '\ufeff':
				// MOTD prefix or zero-width separator.
			case r == '\n':
				return nil
			default:
				other++
			}
		}
	}
	// Keep ordinary coloured prose and short progress bars selectable.
	// Dense background changes also identify ASCII shading without blocks.
	mixed := rich && ((pixels >= 4 && pixels >= other) || (backgrounds >= 8 && pixels+other >= 16))
	if !(pixels > 0 && other == 0) && !mixed {
		return nil
	}
	return a.spanPieces(spans, base, true)
}

// ASCII banners mix punctuation, lettering and spacer rows. Use the same
// cell grid as block art, leaving ordinary MOTD prose selectable.
func (a *App) motdPieces(body, raw string, base color.NRGBA, rich bool) []styledPiece {
	if strings.TrimSpace(body) != "" && strings.IndexFunc(body, graphicRune) < 0 &&
		!strings.ContainsAny(body, "_|/\\") && !strings.Contains(body, "  ") {
		return nil
	}
	if rich {
		if pieces := a.spanPieces(appearance.Parse(raw), base, true); len(pieces) > 0 {
			return pieces
		}
	}
	if body == "" {
		body = " "
	}
	return []styledPiece{{text: body, fg: base}}
}

func graphicRune(r rune) bool { return r >= '\u2500' && r <= '\u259f' }

// layoutArt measures the active font once for the row. Round absolute
// column boundaries so changing colour never shifts the following cells.
func (a *App) layoutArt(gtx layout.Context, pieces []styledPiece) layout.Dimensions {
	return a.layoutArtBody(gtx, pieces, nil)
}

func (a *App) layoutArtBody(gtx layout.Context, pieces []styledPiece, b *bodyLayout) layout.Dimensions {
	maxW := gtx.Constraints.Max.X
	label := a.mono(chatSize, a.col.Fg, "M")
	label.Shaper.LayoutString(text.Parameters{
		Font: label.Font, PxPerEm: fixed.I(gtx.Sp(label.TextSize)), MaxWidth: maxW, Locale: gtx.Locale,
	}, label.Text)
	g, ok := label.Shaper.NextGlyph()
	if !ok || g.Advance <= 0 || maxW == 0 {
		return layout.Dimensions{}
	}
	height := g.Ascent.Ceil() + g.Descent.Ceil()
	edge := func(col int) int { return (fixed.Int26_6(col) * g.Advance).Round() }
	gtx.Constraints.Min = image.Point{}
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	col, y, width := 0, 0, 0
	for _, p := range pieces {
		for _, r := range p.text {
			if r == '\u200b' || r == '\ufeff' {
				if b != nil {
					b.runes++
				}
				continue
			}
			if col > 0 && edge(col+1) > maxW {
				col = 0
				y += height
			}
			x, end := edge(col), edge(col+1)
			if b != nil {
				b.add(image.Rect(x, y, end, y+height), 1, false)
			}
			off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
			size := image.Pt(min(end, maxW)-x, height)
			if p.hasBG {
				fill(gtx, p.bg, size)
			}
			switch r {
			case ' ', '\u00a0':
			case '█':
				fill(gtx, p.fg, size)
			case '▀', '▄', '▌', '▐':
				rect := image.Rectangle{Max: size}
				switch r {
				case '▀':
					rect.Max.Y = size.Y / 2
				case '▄':
					rect.Min.Y = size.Y / 2
				case '▌':
					rect.Max.X = size.X / 2
				case '▐':
					rect.Min.X = size.X / 2
				}
				st := clip.Rect(rect).Push(gtx.Ops)
				fill(gtx, p.fg, size)
				st.Pop()
			default:
				a.mono(chatSize, p.fg, string(r)).Layout(gtx)
			}
			off.Pop()
			width = max(width, end)
			col++
		}
	}
	return layout.Dimensions{Size: image.Pt(min(width, maxW), y+height)}
}
