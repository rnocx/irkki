package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
	"image/color"
)

var background = color.NRGBA{R: 8, G: 13, B: 16, A: 255}
var panel = color.NRGBA{R: 13, G: 21, B: 25, A: 255}
var accent = color.NRGBA{R: 110, G: 231, B: 192, A: 255}
var muted = color.NRGBA{R: 134, G: 160, B: 155, A: 255}

type irkkiTheme struct {
	palette palette
	font    fyne.Resource
	size    float32
}

func (t irkkiTheme) Color(n fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	p := t.palette
	if p.Name == "" {
		p = defaultPalette
	}
	bg, fg := p.Background, p.Foreground
	sidebar := mix(bg, fg, .035)
	subtle := mix(bg, fg, .62)
	switch n {
	case theme.ColorNameBackground:
		return bg
	case theme.ColorNameForegroundOnPrimary:
		black, white := color.NRGBA{0, 0, 0, 255}, color.NRGBA{255, 255, 255, 255}
		a := readableFor(p.Accent, p)
		if contrast(a, black) > contrast(a, white) {
			return black
		}
		return white
	case theme.ColorNameForeground:
		return fg
	case theme.ColorNamePrimary, theme.ColorNameHyperlink:
		return readableFor(p.Accent, p)
	case theme.ColorNameFocus:
		// Fyne paints focused rows with this and draws text over it. Some accents
		// are as bright as the text, so only blend a little.
		return tint(bg, fg, p.Accent, .35)
	case theme.ColorNameButton, theme.ColorNameInputBackground, theme.ColorNameMenuBackground, theme.ColorNameOverlayBackground:
		return sidebar
	case theme.ColorNameDisabled, theme.ColorNamePlaceHolder:
		return subtle
	case theme.ColorNameSelection:
		if contrast(p.Selection, fg) >= 4.5 {
			return p.Selection
		}
		return tint(bg, fg, p.Accent, .25)
	case theme.ColorNameSeparator, theme.ColorNameInputBorder:
		return mix(bg, p.Accent, .12)
	case theme.ColorNameHover:
		return mix(bg, fg, .08)
	}
	return theme.DefaultTheme().Color(n, theme.VariantDark)
}
func (t irkkiTheme) Font(s fyne.TextStyle) fyne.Resource {
	if t.font != nil && s.Monospace {
		return t.font
	}
	return theme.DefaultTheme().Font(s)
}
func (irkkiTheme) Icon(n fyne.ThemeIconName) fyne.Resource { return theme.DefaultTheme().Icon(n) }
func (t irkkiTheme) Size(n fyne.ThemeSizeName) float32 {
	switch n {
	case theme.SizeNameText:
		if t.size >= 10 {
			return t.size
		}
		return 13
	case theme.SizeNamePadding:
		return 4
	case theme.SizeNameInnerPadding:
		return 5
	case theme.SizeNameLineSpacing:
		return 1
	case theme.SizeNameInlineIcon:
		return 14
	case theme.SizeNameInputRadius:
		return 10
	case theme.SizeNameButtonRadius:
		return 20
	case theme.SizeNameSelectionRadius, theme.SizeNameCardRadius, theme.SizeNameDialogRadius, theme.SizeNamePopupRadius:
		return 8
	}
	return theme.DefaultTheme().Size(n)
}

// tint blends bg toward accent by up to amount, backing off until fg text
// still has a contrast of 5.
func tint(bg, fg, accent color.NRGBA, amount float64) color.NRGBA {
	for a := amount; a > 0; a -= .02 {
		if c := mix(bg, accent, a); contrast(c, fg) >= 5 {
			return c
		}
	}
	return bg
}
