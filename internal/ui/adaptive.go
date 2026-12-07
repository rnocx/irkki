package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"fyne.io/fyne/v2"
	"github.com/rnocx/irkki/internal/wallpaper"
	"github.com/rnocx/irkki/internal/windowfx"
	"image/color"
	"os"
	"time"
)

type adaptiveState struct {
	sequence               int
	fingerprint, lastError string
}

func adaptivePalette(colors []color.NRGBA) (palette, error) {
	if len(colors) == 0 {
		return palette{}, fmt.Errorf("wallpaper has no visible colors")
	}
	dominant := colors[0]
	accentColor := dominant
	best := -1
	for _, c := range colors {
		chroma := int(max(c.R, c.G, c.B)) - int(min(c.R, c.G, c.B))
		if chroma > best {
			best = chroma
			accentColor = c
		}
	}
	p := defaultPalette
	p.Name = "Adaptive wallpaper"
	p.Background = mix(color.NRGBA{10, 12, 16, 255}, dominant, .22)
	p.Foreground = mix(dominant, color.NRGBA{244, 247, 251, 255}, .88)
	p.Accent = readableFor(accentColor, p)
	p.Selection = mix(p.Background, p.Accent, .24)
	for i, c := range p.ANSI {
		p.ANSI[i] = readableFor(mix(c, accentColor, .22), p)
	}
	p.ANSI[0] = p.Background
	p.ANSI[7] = p.Foreground
	p.ANSI[15] = p.Foreground
	return p, nil
}
func (v *view) refreshAdaptive(force bool) {
	if v.app.Preferences().String("themeName") != "Adaptive wallpaper" {
		return
	}
	owner := v.adaptiveState
	if v.workspace != nil {
		if v.workspace.closed {
			return
		}
		owner = v.workspace.adaptive
	}
	path := v.app.Preferences().String("adaptiveImage")
	if path == "" {
		detected, err := windowfx.Wallpaper(v.w)
		if err != nil {
			if owner.lastError != err.Error() {
				owner.lastError = err.Error()
				v.append("Server", "Adaptive theme: desktop wallpaper unavailable. Choose an image in Appearance settings.")
			}
			return
		}
		path = detected
	}
	info, err := os.Stat(path)
	if err != nil {
		if owner.lastError != err.Error() {
			owner.lastError = err.Error()
			v.append("Server", "Adaptive theme: cannot read the selected wallpaper. Choose another image.")
		}
		return
	}
	fingerprint := fmt.Sprintf("%s:%d:%d", path, info.Size(), info.ModTime().UnixNano())
	if !force && owner.fingerprint == fingerprint {
		return
	}
	owner.fingerprint = fingerprint
	owner.sequence++
	sequence := owner.sequence
	go func() {
		colors, err := wallpaper.Load(path)
		var p palette
		if err == nil {
			p, err = adaptivePalette(colors)
		}
		fyne.Do(func() {
			if owner.sequence != sequence || v.app.Preferences().String("themeName") != "Adaptive wallpaper" || (v.workspace != nil && v.workspace.closed) {
				return
			}
			if err != nil {
				owner.fingerprint = ""
				if owner.lastError != err.Error() {
					owner.lastError = err.Error()
					v.append("Server", "Adaptive theme: image could not be decoded. Choose PNG, JPEG, WebP, GIF or a macOS-supported image.")
				}
				return
			}
			owner.lastError = ""
			data, _ := json.Marshal(p)
			v.app.Preferences().SetString("adaptivePalette", string(data))
			v.applyAppearance(p, activeFont, activeFontSize)
		})
	}()
}
func (s *workspace) watchWallpaper() {
	ctx, cancel := context.WithCancel(context.Background())
	s.wallpaperCancel = cancel
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				fyne.Do(func() {
					if !s.closed && s.active != nil {
						s.active.view.refreshAdaptive(false)
					}
				})
			}
		}
	}()
}
