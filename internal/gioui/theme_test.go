//go:build cgo && !ci

package gioui

import (
	"image/color"
	"testing"

	"github.com/rnocx/irkki/internal/appearance"
)

func TestDesktopContrast(t *testing.T) {
	cat := appearance.Catalog(nil)
	if len(cat) < 10 {
		t.Fatalf("only %d themes", len(cat))
	}
	for name, p := range cat {
		t.Run(name, func(t *testing.T) {
			c := newColors(p)
			check := func(role string, fg color.NRGBA, backgrounds ...color.NRGBA) {
				t.Helper()
				for _, bg := range backgrounds {
					if r := appearance.Contrast(fg, bg); r < minContrast {
						t.Errorf("%s on %v: %.2f:1", role, bg, r)
					}
				}
			}
			check("text", c.Fg, c.Bg, c.Panel, c.Input, c.Dialog, c.Hover, c.Lit, c.Selection, c.Highlight)
			check("secondary", c.Secondary, c.Panel, c.Bg, c.Hover)
			check("muted", c.Muted, c.Panel, c.Bg, c.Input, c.Dialog, c.Hover)
			check("time", c.Timestamp, c.Bg, c.Highlight)
			check("accent", c.Accent, c.Bg, c.Panel, c.Input, c.Dialog, c.Hover)
			check("selected", c.LitFg, c.Lit, c.Hover)
			check("unread", c.BadgeFg, c.Badge)
			check("mention", c.Mention, c.Bg, c.Highlight)
			for _, slot := range nickSlots {
				check("nick", c.ANSI[slot], c.Panel, c.Bg, c.Highlight, c.Hover)
			}
			for _, slot := range []int{1, 2, 8, 12} {
				check("event", c.Event[slot], c.Bg, c.Highlight)
			}
			if appearance.Contrast(c.Lit, c.Panel) < 1.3 || appearance.Contrast(c.Lit, c.Hover) < 1.15 {
				t.Errorf("selected row too close to panel or hover")
			}
			if appearance.Contrast(c.Selection, c.Input) < 1.25 || c.Selection == c.Lit {
				t.Errorf("indistinct text selection")
			}
		})
	}
}
