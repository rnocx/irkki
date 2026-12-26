//go:build cgo && !ci

package gioui

import (
	"image/color"
	"testing"

	"github.com/rnocx/irkki/internal/appearance"
)

func TestEditorContrast(t *testing.T) {
	for name, p := range appearance.Catalog(nil) {
		c := newColors(p)
		for _, bg := range []color.NRGBA{c.Bg, c.Dialog, c.Panel, c.Input} {
			if r := appearance.Contrast(c.fieldBorder(), bg); r < 3 {
				t.Errorf("%s: field outline on %v has contrast %.2f:1", name, bg, r)
			}
		}
		for _, fg := range []color.NRGBA{c.Fg, c.Secondary, c.Accent} {
			if r := min(appearance.Contrast(fg, c.Bg), appearance.Contrast(fg, c.Input)); r < minContrast {
				t.Errorf("%s: field color %v has contrast %.2f:1", name, fg, r)
			}
		}
	}
}

func TestSharingFieldNavigation(t *testing.T) {
	r := newKeyRig(t)
	r.open(func() { r.a.openSettings("sharing") })
	f := &r.a.settings.share
	r.walk("sharing", []any{&f.jirafeau, &f.litter, &f.privatebin, &f.saveBtn})
}

func TestEditorOverlayFocus(t *testing.T) {
	r := newKeyRig(t)
	a := r.a
	r.open(a.openSwitcher)
	if !r.focused(&a.switcher.ed) {
		t.Fatal("switcher lost focus")
	}
	r.open(func() {
		a.closeSwitcher()
		n := a.networks()[0]
		n.BeginList()
		a.openBrowser(n, "test")
	})
	r.walk("channel browser", []any{&a.browser.query, &a.browser.min})
}
