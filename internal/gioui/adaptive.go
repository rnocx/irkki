//go:build cgo && !ci

package gioui

import (
	"fmt"
	"image/color"
	"os"
	"time"

	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/wallpaper"
)

// The adaptive palette takes its colours from the desktop wallpaper (or an
// image chosen in Settings). The old Fyne client also made the window
// translucent so the wallpaper showed through; Gio windows cannot be, so only
// the colours are ported: a dark background tinted by the dominant colour, the
// most saturated colour as the accent, and the ANSI colours leaning towards
// it. It is a setting of its own ([desktop] adaptive_palette), and choosing a
// theme in Settings turns it off.

const adaptiveName = "Adaptive wallpaper"

// adaptiveWatch is how often the wallpaper is checked for a change.
const adaptiveWatch = 30 * time.Second

type adaptiveState struct {
	on          bool
	image       string // chosen image; "" means the desktop wallpaper
	fingerprint string // path, size and mtime of what the palette was built from
	err         string // why the last attempt failed
	source      string // what the palette was built from, for Settings
	seq         int    // newest request; older answers are dropped
	base        string // the theme to go back to when switched off
}

// adaptivePalette builds a palette from sampled wallpaper colours.
func adaptivePalette(colors []color.NRGBA) (appearance.Palette, error) {
	if len(colors) == 0 {
		return appearance.Palette{}, fmt.Errorf("the image has no visible colours")
	}
	dominant, accent, best := colors[0], colors[0], -1
	for _, c := range colors {
		if chroma := int(max(c.R, c.G, c.B)) - int(min(c.R, c.G, c.B)); chroma > best {
			best, accent = chroma, c
		}
	}
	p := appearance.DefaultPalette
	p.Name = adaptiveName
	p.Background = mix(color.NRGBA{10, 12, 16, 255}, dominant, .22)
	p.Foreground = mix(dominant, color.NRGBA{244, 247, 251, 255}, .88)
	p.Accent = appearance.Readable(accent, p)
	p.Selection = mix(p.Background, p.Accent, .24)
	for i, c := range p.ANSI {
		p.ANSI[i] = appearance.Readable(mix(c, accent, .22), p)
	}
	p.ANSI[0] = p.Background
	p.ANSI[7], p.ANSI[15] = p.Foreground, p.Foreground
	return p, nil
}

// refreshAdaptive rebuilds the palette when the wallpaper changed (or always
// with force). The image is read off the UI goroutine. Caller holds the lock.
func (a *App) refreshAdaptive(force bool) {
	s := &a.adaptive
	if !s.on {
		return
	}
	path := s.image
	if path == "" {
		detected, err := a.wallpaperPath()
		if err != nil {
			s.err = "The desktop wallpaper could not be found on this system. Choose an image instead."
			return
		}
		path = detected
	}
	info, err := os.Stat(path)
	if err != nil {
		s.err = "The wallpaper image cannot be read: " + err.Error()
		return
	}
	fingerprint := fmt.Sprintf("%s:%d:%d", path, info.Size(), info.ModTime().UnixNano())
	if !force && s.fingerprint == fingerprint && s.err == "" {
		return
	}
	s.fingerprint = fingerprint
	s.seq++
	seq := s.seq
	go func() {
		colors, err := wallpaper.Load(path)
		var p appearance.Palette
		if err == nil {
			p, err = adaptivePalette(colors)
		}
		a.update(func() {
			if s.seq != seq || !s.on {
				return
			}
			if err != nil {
				s.fingerprint = ""
				s.err = "The image could not be read: " + err.Error() + ". Use PNG, JPEG, GIF or WebP."
				return
			}
			s.err, s.source = "", path
			a.setPalette(p)
		})
	}()
}

// setAdaptive switches the palette on or off and saves the choice.
func (a *App) setAdaptive(on bool) {
	s := &a.adaptive
	if s.on == on {
		return
	}
	s.on = on
	if on {
		s.base = a.themeName
		a.refreshAdaptive(true)
	} else {
		s.seq++ // drop an answer still being computed
		s.err, s.source, s.fingerprint = "", "", ""
		if p, ok := appearance.Catalog(a.customThemes)[s.base]; ok {
			a.setPalette(p)
		} else {
			a.setPalette(appearance.DefaultPalette)
		}
	}
	a.saveDesktop(func(d *core.DesktopSettings) { d.AdaptivePalette = on })
}

// chooseAdaptiveImage uses an image file as the colour source.
func (a *App) chooseAdaptiveImage(path string) error {
	if _, err := os.Stat(path); err != nil {
		return err
	}
	a.adaptive.image = path
	a.saveDesktop(func(d *core.DesktopSettings) { d.AdaptiveImage = path })
	if a.adaptive.on {
		a.refreshAdaptive(true)
	}
	return nil
}

// watchWallpaper checks for a changed wallpaper while the adaptive palette is
// on. It is one goroutine for the life of the window.
func (a *App) watchWallpaper() {
	go func() {
		for range time.Tick(adaptiveWatch) {
			a.update(func() { a.refreshAdaptive(false) })
		}
	}()
}
