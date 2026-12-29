package appearance

import "image/color"

// ArtANSI preserves the first 16 IRC colours. In pictures
// they encode pixels: keep distinct reds, cyans and true black even when
// the theme uses the same pastel for normal and bright colours. The slots
// here are in the ANSI order used by appearance.Color.
var ArtANSI = [16]color.NRGBA{
	{0, 0, 0, 255}, {127, 0, 0, 255}, {0, 147, 0, 255}, {252, 127, 0, 255},
	{0, 0, 127, 255}, {156, 0, 156, 255}, {0, 147, 147, 255}, {210, 210, 210, 255},
	{127, 127, 127, 255}, {255, 0, 0, 255}, {0, 252, 0, 255}, {255, 255, 0, 255},
	{0, 0, 252, 255}, {255, 0, 255, 255}, {0, 255, 255, 255}, {255, 255, 255, 255},
}

func GraphicRune(r rune) bool { return r >= '\u2500' && r <= '\u259f' }

// IsArt distinguishes pictures from ordinary text and short progress bars.
// Pass rich when the row contains formatting codes.
func IsArt(spans []Span, rich bool) bool {
	pixels, other, backgrounds := 0, 0, 0
	for _, s := range spans {
		bg := s.Style.BG != "" || s.Style.Reverse
		if bg {
			backgrounds++
		}
		for _, r := range s.Text {
			switch {
			case GraphicRune(r):
				pixels++
			case r == ' ' || r == '\t' || r == '\u00a0':
				if bg {
					pixels++
				}
			case r == '-' || r == '\u200b' || r == '\ufeff':
				// MOTD prefix or zero-width separator.
			case r == '\n':
				return false
			default:
				other++
			}
		}
	}
	// Keep ordinary coloured prose and short progress bars selectable.
	// Dense background changes also identify ASCII shading without blocks.
	mixed := rich && ((pixels >= 4 && pixels >= other) || (backgrounds >= 8 && pixels+other >= 16))
	return pixels > 0 && other == 0 || mixed
}
