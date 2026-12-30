package appearance

import (
	"image/color"
	"testing"
)

func TestEveryThemeHasAReadableLinkColor(t *testing.T) {
	for name, p := range Catalog(nil) {
		c, ok := p.LinkColor(p.Background, p.Foreground)
		if !ok || Contrast(c, p.Background) < 3.5 || distance(c, p.Foreground) < 60 {
			t.Errorf("%s: link color %v on %v beside %v", name, c, p.Background, p.Foreground)
		}
	}
	white := color.NRGBA{255, 255, 255, 255}
	mono := Palette{Foreground: white, Accent: white, Background: color.NRGBA{A: 255}}
	for i := range mono.ANSI {
		mono.ANSI[i] = white
	}
	if c, ok := mono.LinkColor(mono.Background, white); ok {
		t.Errorf("monochrome theme gave links %v", c)
	}
}
