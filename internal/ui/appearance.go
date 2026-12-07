package ui

import (
	"encoding/json"
	"fmt"
	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/core"
	"image/color"
	"io"
	"os"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"golang.org/x/image/font/sfnt"
)

type palette = appearance.Palette
type customTheme = appearance.CustomTheme

var defaultPalette = appearance.DefaultPalette
var activePalette = defaultPalette
var activeFont fyne.Resource
var activeFontSize float32 = 13
var foreground color.Color = defaultPalette.Foreground

func parseHex(s string) (color.NRGBA, error)          { return appearance.ParseHex(s) }
func parseTheme(n, s string) (palette, error)         { return appearance.ParseTheme(n, s) }
func themeCatalog(c []customTheme) map[string]palette { return appearance.Catalog(c) }
func catalogNames(c map[string]palette) []string      { return appearance.Names(c) }
func mix(a, b color.NRGBA, amount float64) color.NRGBA {
	blend := func(x, y uint8) uint8 { return uint8(float64(x)*(1-amount) + float64(y)*amount) }
	return color.NRGBA{blend(a.R, b.R), blend(a.G, b.G), blend(a.B, b.B), 255}
}
func boundedRead(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("file is too large")
	}
	return data, nil
}
func fontResource(name string, data []byte) (fyne.Resource, error) {
	if _, err := sfnt.Parse(data); err != nil {
		return nil, fmt.Errorf("choose a valid single-face TTF or OTF font: %w", err)
	}
	return fyne.NewStaticResource(name, data), nil
}
func loadFont(path string) (fyne.Resource, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := boundedRead(f, 10<<20)
	if err != nil {
		return nil, err
	}
	return fontResource(path, data)
}
func (v *view) loadAppearance() {
	p := v.app.Preferences()
	_ = json.Unmarshal([]byte(p.String("customThemes")), &v.customThemes)
	themeName := p.StringWithFallback("themeName", "Irkki")
	if cfg, err := core.LoadConfig(); err == nil && cfg.Theme.Name != "" {
		themeName = cfg.Theme.Name
		v.customThemes = nil
		for _, custom := range cfg.Theme.CustomThemes {
			v.customThemes = append(v.customThemes, customTheme{Name: custom.Name, Text: custom.Text})
		}
	}
	selected := themeCatalog(v.customThemes)[themeName]
	if themeName == "Adaptive wallpaper" {
		selected = defaultPalette
		_ = json.Unmarshal([]byte(p.String("adaptivePalette")), &selected)
		selected.Name = "Adaptive wallpaper"
	}
	if selected.Name == "" {
		selected = defaultPalette
	}
	size := float32(p.FloatWithFallback("fontSize", 13))
	if size < 10 || size > 24 {
		size = 13
	}
	v.fontPath = p.String("fontPath")
	var font fyne.Resource
	if chosen := p.String("fontChoice"); chosen != "" && chosen != "Custom file" {
		font, _ = bundledFont(chosen)
		v.fontPath = ""
	} else if v.fontPath != "" {
		font, _ = loadFont(v.fontPath)
	}
	v.applyAppearance(selected, font, size)
}
func (v *view) applyAppearance(p palette, font fyne.Resource, size float32) {
	oldFG, oldAccent, oldMuted := foreground, accent, muted
	oldSize := activeFontSize
	activePalette = p
	activeFont = font
	activeFontSize = size
	foreground = p.Foreground
	background = p.Background
	panel = mix(p.Background, p.Foreground, .035)
	accent = readableFor(p.Accent, p)
	muted = mix(p.Background, p.Foreground, .62)
	v.app.Settings().SetTheme(irkkiTheme{palette: p, font: font, size: size})
	targets := []*view{v}
	if v.workspace != nil {
		targets = nil
		for _, network := range v.workspace.networks {
			targets = append(targets, network.view)
		}
	}
	for _, target := range targets {
		target.rowCache = nil
		for _, text := range target.chromeLabels {
			if text.Color == oldFG || text.Color == color.White {
				text.Color = foreground
			} else if text.Color == oldAccent {
				text.Color = accent
			} else if text.Color == oldMuted {
				text.Color = muted
			}
			text.TextSize = text.TextSize / oldSize * size
			text.Refresh()
		}
		for _, rect := range target.surfaces {
			rect.FillColor = panel
			rect.Refresh()
		}
		if target.feed != nil {
			target.render()
			target.memberList.Refresh()
		}
	}

}
func (v *view) chromeLabel(s string, size float32, c color.Color, bold bool) *canvas.Text {
	t := textLabel(s, size, c, bold)
	t.TextStyle.Monospace = false
	v.chromeLabels = append(v.chromeLabels, t)
	return t
}

func contrast(a, b color.NRGBA) float64                { return appearance.Contrast(a, b) }
func readable(c color.NRGBA) color.NRGBA               { return appearance.Readable(c, activePalette) }
func readableFor(c color.NRGBA, p palette) color.NRGBA { return appearance.Readable(c, p) }
