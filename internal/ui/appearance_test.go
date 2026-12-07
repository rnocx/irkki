package ui

import (
	"bytes"
	"encoding/json"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"image/color"
	"os"
	"path/filepath"
	"testing"
)

func TestBundledThemesAndGhosttyImport(t *testing.T) {
	catalog := themeCatalog(nil)
	if len(catalog) != 18 {
		t.Fatalf("got %d themes, want 18", len(catalog))
	}
	nord := catalog["Nord"]
	if nord.Background != (color.NRGBA{46, 52, 64, 255}) {
		t.Fatal("Nord colors changed")
	}
	p, err := parseTheme("custom", "# test\nbackground = #abc\nforeground = 112233\npalette = 6=#123456\ncursor-color = #ff7700\nselection-background = #999999\nunknown-option = ignored")
	if err != nil || p.Background != (color.NRGBA{170, 187, 204, 255}) || p.Accent != (color.NRGBA{255, 119, 0, 255}) {
		t.Fatalf("%+v %v", p, err)
	}
	for _, text := range []string{"nothing useful", "background = nope", "palette = 16=#ffffff", "palette = invalid", "foreground = #1234"} {
		if _, err := parseTheme("bad", text); err == nil {
			t.Fatalf("accepted %q", text)
		}
	}
}
func TestAppearanceKeepsSessionAndAdaptsChrome(t *testing.T) {
	v := featureView(t)
	v.jumpBuffer("#go")
	v.input.setTextAtEnd("keep my draft")
	v.addLine("#go", chatLine{Author: "mira", Text: "keep my messages"}, true)
	id := v.history["#go"][0].ID
	p := themeCatalog(nil)["Catppuccin Latte"]
	font, err := fontResource("mono.ttf", theme.DefaultTheme().Font(fyne.TextStyle{Monospace: true}).Content())
	if err != nil {
		t.Fatal(err)
	}
	v.applyAppearance(p, font, 16)
	if !v.ready || v.target != "#go" || v.input.Text != "keep my draft" || v.history["#go"][0].ID != id {
		t.Fatal("theme change reset session")
	}
	if v.title.Color != p.Foreground || v.title.TextSize != 16 || activeFont != font || theme.TextSize() != 16 {
		t.Fatal("appearance was not applied throughout UI")
	}
	for _, r := range v.surfaces {
		if r.FillColor != panel {
			t.Fatal("sidebar kept old background")
		}
	}
	for _, nick := range []string{"mira", "alex", "jonas", "noah"} {
		c := nickColor(nick).(color.NRGBA)
		if contrast(c, p.Background) < 3.5 {
			t.Fatal("unreadable light-theme nickname")
		}
	}
}
func TestFontValidationAndSavedAppearance(t *testing.T) {
	if _, err := fontResource("bad.ttf", []byte("not a font")); err == nil {
		t.Fatal("invalid font accepted")
	}
	a := test.NewApp()
	defer a.Quit()
	prefs := a.Preferences()
	custom := []customTheme{{Name: "Custom: mine", Text: "background = #101010\nforeground = #eeeeee\npalette = 6=#aaddaa"}}
	data, _ := json.Marshal(custom)
	prefs.SetString("customThemes", string(data))
	prefs.SetString("themeName", "Custom: mine")
	prefs.SetFloat("fontSize", 15)
	prefs.SetString("fontPath", "/font/that/does/not/exist.ttf")
	v := newView(a)
	defer v.w.Close()
	if activePalette.Name != "Custom: mine" || activeFontSize != 15 || activeFont != nil {
		t.Fatal("saved custom theme or font fallback not restored")
	}
}

func TestCustomFontLoadsFromSavedFile(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	data := theme.DefaultTheme().Font(fyne.TextStyle{Monospace: true}).Content()
	path := filepath.Join(t.TempDir(), "custom.ttf")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	a.Preferences().SetString("fontPath", path)
	a.Preferences().SetFloat("fontSize", 17)
	v := newView(a)
	defer v.w.Close()
	if activeFont == nil || !bytes.Equal(activeFont.Content(), data) || activeFontSize != 17 {
		t.Fatal("saved custom font not loaded")
	}
	if !bytes.Equal(v.app.Settings().Theme().Font(fyne.TextStyle{Monospace: true}).Content(), data) {
		t.Fatal("custom transcript font not supplied to Fyne")
	}
}

func TestBundledFontPresetsNeedNoFilesystem(t *testing.T) {
	for _, name := range bundledFontNames {
		resource, err := bundledFont(name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if name != "Built-in Mono" && resource == nil {
			t.Fatal("missing bundled font", name)
		}
	}
	a := test.NewApp()
	defer a.Quit()
	a.Preferences().SetString("fontChoice", "Iosevka Term")
	a.Preferences().SetString("fontPath", "/does/not/exist")
	v := newView(a)
	defer v.w.Close()
	if activeFont == nil || activeFont.Name() != "IosevkaTerm-Regular.ttf" || v.fontPath != "" {
		t.Fatal("preset tried to use the filesystem")
	}
}

func TestAdaptivePaletteUsesWallpaperAndPreservesContrast(t *testing.T) {
	colors := []color.NRGBA{{20, 70, 120, 255}, {210, 80, 100, 255}}
	p, err := adaptivePalette(colors)
	if err != nil || p.Name != "Adaptive wallpaper" || p.Background == defaultPalette.Background {
		t.Fatal("wallpaper did not influence theme")
	}
	if contrast(p.Background, p.Foreground) < 7 || contrast(p.Background, p.Accent) < 3.5 {
		t.Fatal("adaptive colors have poor contrast")
	}
	if _, err := adaptivePalette(nil); err == nil {
		t.Fatal("empty wallpaper accepted")
	}
	a := test.NewApp()
	defer a.Quit()
	data, _ := json.Marshal(p)
	a.Preferences().SetString("themeName", "Adaptive wallpaper")
	a.Preferences().SetString("adaptivePalette", string(data))
	v := newView(a)
	defer v.w.Close()
	if activePalette.Background != p.Background {
		t.Fatal("cached adaptive palette not restored")
	}
}
