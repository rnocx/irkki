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
	// Lit is the background of a selected row or chip and LitFg the text on
	// it. Unlike Selection, which a theme may make as dark as its text, the
	// pair always reads (contrast 4.5:1 or better where the theme allows it).
	Lit, LitFg color.NRGBA
	ANSI       [16]color.NRGBA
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
	c.Lit, c.LitFg = selectionPair(p)
	return c
}

// minContrast is the WCAG AA ratio for body text.
const minContrast = 4.5

// selectionPair picks the selected-row background and its text colour: the
// accent over the window colour, weakened until the foreground reads on it,
// and the accent for the text when that reads too, else the foreground.
func selectionPair(p appearance.Palette) (bg, fg color.NRGBA) {
	want := selectionTarget(p)
	bg = p.Background
	for _, t := range []float64{.22, .18, .14, .10, .07, .05, .035, .025, .018, .012} {
		bg = mix(p.Background, p.Accent, t)
		if appearance.Contrast(p.Foreground, bg) >= want {
			break
		}
	}
	fg = p.Accent
	if appearance.Contrast(fg, bg) < want {
		fg = p.Foreground
	}
	return bg, fg
}

// selectionTarget is the contrast the selection aims for: 4.5:1, or a little
// under the theme's own text contrast when the theme itself is below that.
func selectionTarget(p appearance.Palette) float64 {
	return min(minContrast, appearance.Contrast(p.Foreground, p.Background)*.95)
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
