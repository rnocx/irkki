package appearance

import (
	"image/color"
	"math"
)

func Contrast(a, b color.NRGBA) float64 {
	lum := func(c color.NRGBA) float64 {
		channel := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= .04045 {
				return x / 12.92
			}
			return math.Pow((x+.055)/1.055, 2.4)
		}
		return .2126*channel(c.R) + .7152*channel(c.G) + .0722*channel(c.B)
	}
	x, y := lum(a), lum(b)
	if x < y {
		x, y = y, x
	}
	return (x + .05) / (y + .05)
}
func Readable(c color.NRGBA, p Palette) color.NRGBA {
	for i := 0; i < 5 && Contrast(c, p.Background) < 3.5; i++ {
		c = mix(c, p.Foreground, .4)
	}
	return c
}

// LinkColor picks a color for links that reads well on bg and stands apart
// from the text around them. It tries the theme's blues first, then its accent
// and cyan. ok is false if none of them will do, as in a monochrome theme.
func (p Palette) LinkColor(bg, text color.NRGBA) (c color.NRGBA, ok bool) {
	for _, c := range []color.NRGBA{p.ANSI[4], p.ANSI[12], p.Accent, p.ANSI[6]} {
		for i := 0; i < 5 && Contrast(c, bg) < 3.5; i++ {
			c = mix(c, p.Foreground, .25)
		}
		if Contrast(c, bg) >= 3.5 && distance(c, text) >= 60 {
			return c, true
		}
	}
	return color.NRGBA{}, false
}

func distance(a, b color.NRGBA) float64 {
	r, g, bl := float64(a.R)-float64(b.R), float64(a.G)-float64(b.G), float64(a.B)-float64(b.B)
	return math.Sqrt(r*r + g*g + bl*bl)
}

// FieldColors keeps values and placeholders readable on the actual editor
// background, which can differ from the surrounding terminal panel.
func FieldColors(p Palette, bg color.NRGBA) (value, hint color.NRGBA) {
	ink := color.NRGBA{A: 255}
	white := color.NRGBA{255, 255, 255, 255}
	if Contrast(white, bg) > Contrast(ink, bg) {
		ink = white
	}
	read := func(start color.NRGBA) color.NRGBA {
		for i := 0; i < 20; i++ {
			c := mix(start, ink, float64(i)/20)
			if Contrast(c, bg) >= 4.5 {
				return c
			}
		}
		return ink
	}
	value = read(p.Foreground)
	return value, read(mix(value, bg, .25))
}

// SpanColors resolves reverse video and keeps prose legible. Art preserves
// the original foreground and background, including identical colours.
func (pal Palette) SpanColors(st Style, base, ink color.NRGBA, art bool) (fg, bg color.NRGBA, hasBG bool) {
	pick := func(spec string, fallback color.NRGBA) (color.NRGBA, bool) {
		if spec == "" {
			return fallback, false
		}
		c := Color(spec, fallback, pal)
		n, ok := c.(color.NRGBA)
		if !ok {
			return fallback, false
		}
		return n, true
	}
	fg, _ = pick(st.FG, base)
	bg, hasBG = pick(st.BG, pal.Background)
	if st.Reverse {
		// Swap what the text looks like with what is behind it; either
		// may be the theme default.
		fg, bg, hasBG = bg, fg, true
	}
	if art {
		return
	}
	if hasBG {
		// Keep text legible on whatever background the sender chose.
		if Contrast(fg, bg) < 3 {
			fg = pal.Background
			if Contrast(fg, bg) < Contrast(ink, bg) {
				fg = ink
			}
		}
	} else {
		fg = Readable(fg, pal)
	}
	return
}
