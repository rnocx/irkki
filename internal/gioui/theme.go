//go:build cgo && !ci

package gioui

import (
	"embed"
	"fmt"
	"hash/fnv"
	"image/color"
	"slices"
	"strings"
	"sync"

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

// colors holds desktop roles, computed once per theme change. Keep the
// original palette for explicit IRC formatting (including background codes).
type colors struct {
	source                                                    appearance.Palette
	Bg, Panel, Input, Dialog, Border, Hover                   color.NRGBA
	Fg, Secondary, Muted, Timestamp, Accent                   color.NRGBA
	Lit, LitFg, Selection, Highlight, Mention, Badge, BadgeFg color.NRGBA
	ANSI, Event                                               [16]color.NRGBA
}

func mix(a, b color.NRGBA, t float64) color.NRGBA {
	f := func(x, y uint8) uint8 { return uint8(float64(x)*(1-t) + float64(y)*t + .5) }
	return color.NRGBA{f(a.R, b.R), f(a.G, b.G), f(a.B, b.B), 255}
}

const minContrast = 4.5

// toward stops at the first readable shade along the line to end. Mixing
// with black or white preserves the hue of a colourful terminal swatch.
func toward(start, end, bg color.NRGBA, ratio float64) color.NRGBA {
	if appearance.Contrast(start, bg) >= ratio {
		return start
	}
	lo, hi := 0., 1.
	for range 10 {
		mid := (lo + hi) / 2
		if appearance.Contrast(mix(start, end, mid), bg) >= ratio {
			hi = mid
		} else {
			lo = mid
		}
	}
	return mix(start, end, hi)
}

func newColors(p appearance.Palette) colors {
	c := colors{source: p, Bg: p.Background}
	ink, paper := color.NRGBA{A: 255}, color.NRGBA{255, 255, 255, 255}
	if appearance.Contrast(ink, c.Bg) < appearance.Contrast(paper, c.Bg) {
		ink = paper
	}

	// Reserve enough contrast for text even on a selected row. A mid-tone
	// custom background may leave little room for tinting.
	limit := appearance.Contrast(ink, c.Bg) / minContrast
	surface := func(tint color.NRGBA, ratio float64) color.NRGBA {
		for i := 1; i <= 100; i++ {
			shade := mix(c.Bg, tint, float64(i)/100)
			if appearance.Contrast(shade, ink) < minContrast {
				return mix(c.Bg, tint, float64(i-1)/100)
			}
			if appearance.Contrast(shade, c.Bg) >= min(limit, ratio) {
				return shade
			}
		}
		return tint
	}
	accent := p.Accent
	if accent == p.Foreground || accent == p.Background {
		accent = p.ANSI[6]
	}
	accent = toward(accent, ink, c.Bg, minContrast)
	c.Panel = surface(p.Foreground, 1.12)
	c.Input = surface(p.Foreground, 1.07)
	c.Dialog = surface(p.Foreground, 1.16)
	c.Hover = surface(p.Foreground, 1.25)
	c.Border = mix(c.Bg, p.Foreground, .19)
	c.Lit = surface(accent, 1.58)
	c.Badge = surface(accent, 1.32)
	c.Highlight = surface(toward(p.ANSI[1], ink, c.Bg, minContrast), 1.18)

	// A terminal selection may be nearly invisible or designed for reverse
	// video. Keep its tint where possible, with a separate navigation fill.
	c.Selection = p.Selection
	if appearance.Contrast(c.Selection, c.Bg) < 1.45 || appearance.Contrast(c.Selection, ink) < minContrast || appearance.Contrast(c.Selection, c.Bg) > 2 {
		c.Selection = surface(ink, 1.8)
	}
	read := func(col, bg color.NRGBA) color.NRGBA { return toward(col, ink, bg, minContrast) }
	c.Fg = read(p.Foreground, c.Selection)
	c.Fg = read(c.Fg, c.Lit)
	c.Accent = read(accent, c.Hover)
	c.LitFg = read(c.Accent, c.Lit)
	c.BadgeFg = read(c.Accent, c.Badge)
	c.Secondary = read(mix(c.Fg, c.Bg, .20), c.Hover)
	c.Muted = read(p.ANSI[8], c.Hover)
	c.Timestamp = read(mix(c.Muted, c.Bg, .15), c.Highlight)
	c.Mention = read(p.ANSI[1], c.Highlight)
	// Slots 0 and 15 are the endpoints used for explicit black/white IRC text.
	c.ANSI = p.ANSI
	for i := 1; i < 15; i++ {
		col := p.ANSI[i]
		c.ANSI[i] = read(col, c.Hover)
		c.Event[i] = read(mix(c.ANSI[i], c.Muted, .60), c.Highlight)
	}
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

// parsedFaces reads and parses the fonts on first use. A parsed face is safe to
// share between shapers.
var parsedFaces = sync.OnceValues(parseFaces)

// bundledFaces returns the Go fonts and the bundled monospace fonts.
func bundledFaces() ([]font.FontFace, error) {
	faces, err := parsedFaces()
	return slices.Clone(faces), err
}

func parseFaces() ([]font.FontFace, error) {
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
	th.Shaper = newShaper(faces, false)
	th.Palette = material.Palette{Bg: c.Bg, Fg: c.Fg, ContrastBg: c.Accent, ContrastFg: c.Bg}
	th.TextSize = 14
	return th, nil
}

// newShaper builds the text shaper over the bundled faces. With system set,
// glyphs none of them has, such as CJK and emoji, come from the installed
// fonts. That scans the font directories, and makes what is drawn depend on the
// machine, so only the real window asks for it.
func newShaper(faces []font.FontFace, system bool) *text.Shaper {
	options := []text.ShaperOption{text.WithCollection(faces)}
	if !system {
		options = append(options, text.NoSystemFonts())
	}
	return text.NewShaper(options...)
}

// emojiFonts are installed fonts Gio can draw emoji from: bitmap colour fonts
// and monochrome outlines. It cannot paint COLR colour glyphs and leaves them
// blank, so the generic "emoji" family, which may resolve to such a font, is
// not used. Windows ships its colour emoji as COLR; Segoe UI Symbol covers many
// of them in outline.
var emojiFonts = []font.Typeface{"Apple Color Emoji", "Noto Color Emoji", "Segoe UI Symbol", "Noto Emoji"}

// useSystemFonts turns on the system fallback for this client's text.
func (a *App) useSystemFonts() {
	a.systemFonts = true
	a.th.Shaper = newShaper(a.faces, true)
	a.th.Face = a.stack("")
}

// stack is the typeface to ask for when a label wants t ("" for no particular
// one). With system fonts on, the shaper tries the named families, then
// installed look-alikes, and only then the other bundled faces. Naming every
// bundled family keeps them ahead of the system's. The emoji fonts come last:
// no look-alike rule leads to them, so they have to be named.
func (a *App) stack(t font.Typeface) font.Typeface {
	if !a.systemFonts {
		return t
	}
	seen := map[font.Typeface]bool{"": true}
	var names []string
	add := func(name font.Typeface) {
		if !seen[name] {
			seen[name] = true
			names = append(names, string(name))
		}
	}
	add(t)
	for _, f := range a.faces {
		add(f.Font.Typeface)
	}
	for _, name := range emojiFonts {
		add(name)
	}
	return font.Typeface(strings.Join(names, ", "))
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
