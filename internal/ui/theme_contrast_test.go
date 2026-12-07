package ui

import (
	"image/color"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// over lays a maybe-translucent color on an opaque one, like the widget.
func over(top color.Color, under color.NRGBA) color.NRGBA {
	r, g, b, a := top.RGBA()
	if a == 0 {
		return under
	}
	alpha := float64(a) / 65535
	blend := func(t uint32, u uint8) uint8 {
		return uint8(float64(t>>8)/alpha*alpha + float64(u)*(1-alpha))
	}
	return color.NRGBA{blend(r, under.R), blend(g, under.G), blend(b, under.B), 255}
}

func TestTextStaysReadableOnHighlightedRowsInEveryTheme(t *testing.T) {
	for name, p := range themeCatalog(nil) {
		th := irkkiTheme{palette: p}
		fg := th.Color(theme.ColorNameForeground, theme.VariantDark).(color.NRGBA)
		bg := th.Color(theme.ColorNameBackground, theme.VariantDark).(color.NRGBA)
		menu := th.Color(theme.ColorNameMenuBackground, theme.VariantDark).(color.NRGBA)
		// If a theme's text is dim on its own background we can't fix that here.
		required := min(4.5, 0.9*contrast(fg, bg))
		for _, colorName := range []fyne.ThemeColorName{theme.ColorNameSelection, theme.ColorNameHover, theme.ColorNameFocus} {
			highlight := th.Color(colorName, theme.VariantDark)
			for _, under := range []color.NRGBA{bg, menu} {
				if c := contrast(fg, over(highlight, under)); c < required {
					t.Errorf("%s: text on %s over %v has contrast %.1f", name, colorName, under, c)
				}
			}
		}
	}
}
