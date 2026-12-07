package appearance

import (
	"image/color"
	"strconv"
)

func Color(spec string, fallback color.Color, p Palette) color.Color {
	if len(spec) < 2 {
		return fallback
	}
	if spec[0] == '#' {
		c, err := ParseHex(spec)
		if err == nil {
			return c
		}
		return fallback
	}
	n, err := strconv.Atoi(spec[1:])
	if err != nil || n < 0 {
		return fallback
	}
	if spec[0] == 'i' {
		if n == 99 {
			return fallback
		}
		if n < 16 {
			n = []int{15, 0, 4, 2, 9, 1, 5, 3, 11, 10, 6, 14, 12, 13, 8, 7}[n]
		} else if n < 99 {
			c, _ := ParseHex(extendedIRC[n-16])
			return c
		} else {
			return fallback
		}
	}
	if n < 16 {
		return p.ANSI[n]
	}
	if n < 232 {
		n -= 16
		v := []uint8{0, 95, 135, 175, 215, 255}
		return color.NRGBA{v[n/36], v[(n/6)%6], v[n%6], 255}
	}
	if n < 256 {
		v := uint8(8 + (n-232)*10)
		return color.NRGBA{v, v, v, 255}
	}
	return fallback
}
