//go:build cgo && !ci

package gioui

import (
	"embed"
	"fmt"
	"hash/fnv"
	"image/color"
	"strings"

	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/font/opentype"
	"gioui.org/text"
	"gioui.org/widget/material"

	"github.com/rnocx/irkki/internal/appearance"
)

//go:embed fonts/*.ttf
var fontFiles embed.FS

// monoTypeface is the bundled monospace face used for the transcript.
var monoTypeface font.Typeface = "JetBrains Mono"

// colors is the dark mint palette, derived from appearance.DefaultPalette so
// it stays in step with the terminal client's default theme.
type colors struct {
	Bg, Panel, Fg, Muted, Accent, Selection color.NRGBA
	Border, Hover, Highlight, Badge         color.NRGBA
	ANSI                                    [16]color.NRGBA
}

func mix(a, b color.NRGBA, t float64) color.NRGBA {
	f := func(x, y uint8) uint8 { return uint8(float64(x)*(1-t) + float64(y)*t + .5) }
	return color.NRGBA{f(a.R, b.R), f(a.G, b.G), f(a.B, b.B), 255}
}

func newColors(p appearance.Palette) colors {
	c := colors{Bg: p.Background, Fg: p.Foreground, Accent: p.Accent, Selection: p.Selection, ANSI: p.ANSI}
	c.Panel = mix(p.Background, p.Foreground, .035)
	c.Muted = p.ANSI[8]
	c.Border = mix(p.Background, p.Accent, .12)
	c.Hover = mix(p.Background, p.Foreground, .08)
	c.Highlight = mix(p.Background, p.Accent, .10)
	c.Badge = mix(p.Background, p.Accent, .22)
	return c
}

// nickPalette is the ANSI slots a nick colour is picked from, as in the Fyne client.
var nickSlots = []int{2, 3, 4, 5, 6, 9, 13}

func (c colors) nick(nick string) color.NRGBA {
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.ToLower(nick)))
	return c.ANSI[nickSlots[int(h.Sum32())%len(nickSlots)]]
}

// rankColor colours a nicklist group heading or rank symbol. Slots follow
// the Fyne client: owner pink, operator green, voice amber.
func (c colors) rank(slot int) color.NRGBA {
	if slot < 0 {
		return c.Muted
	}
	return c.ANSI[slot]
}

// bundledFaces loads the Go fonts and the bundled monospace fonts.
func bundledFaces() ([]font.FontFace, error) {
	faces := gofont.Collection()
	entries, err := fontFiles.ReadDir("fonts")
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		name, ok := bundledName(e.Name())
		if !ok {
			continue
		}
		data, err := fontFiles.ReadFile("fonts/" + e.Name())
		if err != nil {
			return nil, err
		}
		face, err := opentype.Parse(data)
		if err != nil {
			return nil, fmt.Errorf("font %s: %w", e.Name(), err)
		}
		faces = append(faces, font.FontFace{Font: font.Font{Typeface: font.Typeface(name)}, Face: face})
	}
	return faces, nil
}

func newTheme(c colors, faces []font.FontFace) (*material.Theme, error) {
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(faces))
	th.Palette = material.Palette{Bg: c.Bg, Fg: c.Fg, ContrastBg: c.Accent, ContrastFg: c.Bg}
	th.TextSize = 14
	return th, nil
}

func bundledName(file string) (string, bool) {
	switch file {
	case "JetBrainsMono-Regular.ttf":
		return "JetBrains Mono", true
	case "IosevkaTerm-Regular.ttf":
		return "Iosevka Term", true
	case "FiraCode-Regular.ttf":
		return "Fira Code", true
	case "CascadiaCode-Regular.ttf":
		return "Cascadia Code", true
	}
	return "", false
}
