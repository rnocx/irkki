package appearance

import (
	"image/color"
	"testing"
)

func TestTerminalPaletteUsesWhatTheTerminalReported(t *testing.T) {
	fg, bg := &color.NRGBA{200, 200, 200, 255}, &color.NRGBA{10, 20, 30, 255}
	var ansi [16]*color.NRGBA
	ansi[6] = &color.NRGBA{1, 2, 3, 255}
	p, ok := TerminalPalette(fg, bg, ansi)
	if !ok || p.Name != TerminalTheme {
		t.Fatalf("ok=%v name=%q", ok, p.Name)
	}
	if p.Background != *bg || p.Foreground != *fg {
		t.Error("foreground and background must be the terminal's")
	}
	if p.ANSI[6] != (color.NRGBA{1, 2, 3, 255}) || p.Accent != p.ANSI[6] {
		t.Errorf("accent = %v", p.Accent)
	}
	if p.ANSI[1] != xtermANSI[1] {
		t.Error("slots the terminal did not report should use the xterm colors, not Irkki's")
	}
	if p.Selection == p.Background || p.Selection == p.Foreground {
		t.Errorf("selection = %v", p.Selection)
	}
}

func TestTerminalPaletteWithoutBothColorsFallsBack(t *testing.T) {
	fg := &color.NRGBA{1, 1, 1, 255}
	if p, ok := TerminalPalette(fg, nil, [16]*color.NRGBA{}); ok || p.Background != DefaultPalette.Background || p.Name != TerminalTheme {
		t.Errorf("ok=%v %+v", ok, p)
	}
}

func TestTerminalCatalogAlwaysHasTheTerminalThemeAndCustomThemesCannotTakeItOver(t *testing.T) {
	t.Cleanup(func() { terminal.Store(nil) })
	terminal.Store(nil)
	if _, ok := TerminalCatalog(nil)[TerminalTheme]; !ok || TerminalDetected() {
		t.Fatal("expected the fallback Terminal entry")
	}
	p, _ := TerminalPalette(&color.NRGBA{250, 250, 250, 255}, &color.NRGBA{5, 5, 5, 255}, [16]*color.NRGBA{})
	SetTerminal(p)
	custom := []CustomTheme{{Name: TerminalTheme, Text: "background = #ffffff\nforeground = #000000\n"}}
	got := TerminalCatalog(custom)[TerminalTheme]
	if _, ok := Catalog(nil)[TerminalTheme]; ok {
		t.Error("the plain catalog is for the desktop client and has no Terminal theme")
	}
	if !TerminalDetected() || got.Background != (color.NRGBA{5, 5, 5, 255}) {
		t.Errorf("Terminal theme = %+v", got)
	}
}
