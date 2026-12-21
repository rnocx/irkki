//go:build cgo && !ci

package gioui

import (
	"testing"

	"github.com/rnocx/irkki/internal/appearance"
)

// Selected rows, chips and tabs use Lit and LitFg in every theme.
func TestSelectionReadsInEveryBundledTheme(t *testing.T) {
	cat := appearance.Catalog(nil)
	if len(cat) < 10 {
		t.Fatalf("only %d themes", len(cat))
	}
	for name, p := range cat {
		c := newColors(p)
		want := selectionTarget(p)
		if want < minContrast {
			t.Logf("%s: the theme's own text contrast is %.2f, selection aims for %.2f", name, want/.95, want)
		}
		if r := appearance.Contrast(c.Fg, c.Lit); r < want {
			t.Errorf("%s: text on the selection is %.2f:1", name, r)
		}
		if r := appearance.Contrast(c.LitFg, c.Lit); r < want {
			t.Errorf("%s: selected label is %.2f:1", name, r)
		}
	}
}

func TestSelectionStandsOutFromTheWindow(t *testing.T) {
	for name, p := range appearance.Catalog(nil) {
		c := newColors(p)
		if c.Lit == c.Bg {
			t.Errorf("%s: selection is invisible", name)
		}
	}
}
