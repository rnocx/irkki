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
