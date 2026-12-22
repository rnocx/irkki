//go:build cgo && !ci

package gioui

import (
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/rnocx/irkki/internal/appearance"
)

func TestAdaptivePaletteFollowsTheImage(t *testing.T) {
	if _, err := adaptivePalette(nil); err == nil {
		t.Error("no colours must be an error")
	}
	blue, _ := adaptivePalette([]color.NRGBA{{20, 40, 160, 255}, {120, 120, 120, 255}})
	orange, _ := adaptivePalette([]color.NRGBA{{200, 90, 10, 255}, {120, 120, 120, 255}})
	if blue.Name != adaptiveName || blue.Background == orange.Background || blue.Accent == orange.Accent {
		t.Errorf("palettes should differ: %+v %+v", blue.Background, orange.Background)
	}
	for _, p := range []appearance.Palette{blue, orange} {
		if appearance.Contrast(p.Accent, p.Background) < 3 || appearance.Contrast(p.Foreground, p.Background) < 7 {
			t.Errorf("unreadable palette: accent %.1f fg %.1f", appearance.Contrast(p.Accent, p.Background), appearance.Contrast(p.Foreground, p.Background))
		}
		if p.ANSI[0] != p.Background {
			t.Error("black must be the background")
		}
	}
}

func writePNG(t *testing.T, dir, name string, c color.NRGBA) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 40, 40))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, 255
	}
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAdaptiveReadsAnImageAndSwitchesOff(t *testing.T) {
	a := demoApp(t)
	a.wallpaperPath = func() (string, error) { return "", errors.New("no desktop") }
	dir := t.TempDir()
	img := writePNG(t, dir, "wall.png", color.NRGBA{20, 40, 160, 255})
	a.mgr.Lock()
	base := a.col.Bg
	a.adaptive.image = img
	a.setAdaptive(true)
	a.mgr.Unlock()
	waitFor(t, a, "the wallpaper palette", func() bool { return a.themeName == adaptiveName })
	a.mgr.Lock()
	if a.col.Bg == base || a.adaptive.err != "" || a.adaptive.source != img {
		t.Errorf("not applied: bg %v err %q source %q", a.col.Bg, a.adaptive.err, a.adaptive.source)
	}
	// An unchanged wallpaper is not read again.
	seq := a.adaptive.seq
	a.refreshAdaptive(false)
	if a.adaptive.seq != seq {
		t.Error("an unchanged image was reloaded")
	}
	// Choosing a theme by hand turns it off.
	a.changeTheme("Dracula")
	if a.adaptive.on || a.themeName == adaptiveName {
		t.Error("a chosen theme must end the wallpaper palette")
	}
	a.mgr.Unlock()
}

func TestAdaptiveWithoutAWallpaperExplainsWhy(t *testing.T) {
	a := demoApp(t)
	a.wallpaperPath = func() (string, error) { return "", errors.New("no desktop") }
	a.mgr.Lock()
	defer a.mgr.Unlock()
	before := a.col.Bg
	a.setAdaptive(true)
	if a.adaptive.err == "" || a.col.Bg != before {
		t.Errorf("err %q, bg changed %v", a.adaptive.err, a.col.Bg != before)
	}
	a.setAdaptive(false)
	if a.adaptive.on || a.col.Bg != before {
		t.Error("switching off must restore the theme")
	}
}
