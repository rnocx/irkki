package appearance

import (
	"image/color"
	"sync/atomic"
)

// TerminalTheme is the name of the theme built from the terminal's own colors.
const TerminalTheme = "Terminal"

// xtermANSI is the palette xterm starts with. It fills any slot the terminal
// would not report.
var xtermANSI = [16]color.NRGBA{
	{0, 0, 0, 255}, {205, 0, 0, 255}, {0, 205, 0, 255}, {205, 205, 0, 255},
	{0, 0, 238, 255}, {205, 0, 205, 255}, {0, 205, 205, 255}, {229, 229, 229, 255},
	{127, 127, 127, 255}, {255, 0, 0, 255}, {0, 255, 0, 255}, {255, 255, 0, 255},
	{92, 92, 255, 255}, {255, 0, 255, 255}, {0, 255, 255, 255}, {255, 255, 255, 255},
}

var terminal atomic.Pointer[Palette]

// SetTerminal records the colors the terminal reported. Pass the result of
// TerminalPalette.
func SetTerminal(p Palette) { terminal.Store(&p) }

// TerminalDetected reports whether the Terminal theme has the real colors.
func TerminalDetected() bool { return terminal.Load() != nil }

// TerminalPalette builds the Terminal theme from what the terminal reported,
// following the rules an imported theme uses: the accent is palette color 6 and
// the selection a blend of background and foreground. It needs the foreground
// and background. Without both there is nothing to match, so the caller gets
// the stock palette and false.
func TerminalPalette(fg, bg *color.NRGBA, ansi [16]*color.NRGBA) (Palette, bool) {
	if fg == nil || bg == nil {
		return terminalFallback(), false
	}
	p := Palette{Name: TerminalTheme, Background: *bg, Foreground: *fg, ANSI: xtermANSI}
	for i, c := range ansi {
		if c != nil {
			p.ANSI[i] = *c
		}
	}
	p.Accent = p.ANSI[6]
	p.Selection = mix(p.Background, p.Foreground, .18)
	return p, true
}

func terminalFallback() Palette {
	p := DefaultPalette
	p.Name = TerminalTheme
	return p
}

func currentTerminal() Palette {
	if p := terminal.Load(); p != nil {
		return *p
	}
	return terminalFallback()
}
