//go:build cgo && !ci

package gioui

import (
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/core"
)

const ghosttyTheme = "background = #101820\nforeground = #e0e8f0\ncursor-color = #ff8800\npalette = 1=#aa0000\n"

func TestImportThemeFile(t *testing.T) {
	a := demoApp(t)
	a.openSettings("")
	dir := t.TempDir()
	path := filepath.Join(dir, "night-owl")
	if err := os.WriteFile(path, []byte(ghosttyTheme), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := a.importThemeFile(path); err != nil {
		t.Fatal(err)
	}
	if a.themeName != "night-owl" {
		t.Errorf("theme = %q", a.themeName)
	}
	if a.col.Bg != (color.NRGBA{0x10, 0x18, 0x20, 0xff}) || a.col.Accent != (color.NRGBA{0xff, 0x88, 0x00, 0xff}) {
		t.Errorf("palette not applied: bg %v accent %v", a.col.Bg, a.col.Accent)
	}
	found := false
	for _, n := range a.settings.themes {
		found = found || n == "night-owl"
	}
	if !found || len(a.customThemes) != 1 {
		t.Errorf("the imported theme must be listed: %v / %d custom", a.settings.themes, len(a.customThemes))
	}
	// Importing again replaces rather than duplicates.
	if err := a.importThemeFile(path); err != nil || len(a.customThemes) != 1 {
		t.Errorf("re-import: %v, %d custom", err, len(a.customThemes))
	}
}

func TestImportThemeRejectsBadFiles(t *testing.T) {
	a := demoApp(t)
	for name, data := range map[string]string{"empty": "", "nonsense": "hello world", "badhex": "background = nothex\n", "huge": strings.Repeat("# x\n", 40000)} {
		if err := a.importTheme(name, []byte(data)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	if len(a.customThemes) != 0 {
		t.Errorf("a rejected theme must not be kept: %d", len(a.customThemes))
	}
	for i := 0; i < maxCustom; i++ {
		if err := a.importTheme("t"+string(rune('a'+i)), []byte(ghosttyTheme)); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.importTheme("one-too-many", []byte(ghosttyTheme)); err == nil {
		t.Error("the 21st custom theme must be refused")
	}
}

func TestFontFileBecomesTheTranscriptFont(t *testing.T) {
	a := demoApp(t)
	oldFace, oldSize := monoTypeface, chatSize
	defer func() { monoTypeface, chatSize = oldFace, oldSize }()
	src, err := os.ReadFile("fonts/FiraCode-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "MyMono.ttf")
	if err := os.WriteFile(path, src, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := a.useFontFile(path); err != nil {
		t.Fatal(err)
	}
	if string(monoTypeface) != "Custom: MyMono" || a.customFont != "Custom: MyMono" || a.fontFile != path {
		t.Errorf("typeface %q custom %q file %q", monoTypeface, a.customFont, a.fontFile)
	}
	// The shaper must know the face now: laying a label out must not panic.
	testGtxLabel(a)
	// A second file replaces the first custom face.
	path2 := filepath.Join(t.TempDir(), "Other.ttf")
	_ = os.WriteFile(path2, src, 0o600)
	if err := a.useFontFile(path2); err != nil {
		t.Fatal(err)
	}
	custom := 0
	for _, f := range a.faces {
		if strings.HasPrefix(string(f.Font.Typeface), customPrefix) {
			custom++
		}
	}
	if custom != 1 {
		t.Errorf("%d custom faces registered, want 1", custom)
	}
	// Going back to a bundled font keeps the file but stops using it.
	a.changeFont("Iosevka Term", 14)
	if string(monoTypeface) != "Iosevka Term" {
		t.Errorf("typeface %q", monoTypeface)
	}
	// Bad files are refused and change nothing.
	bad := filepath.Join(t.TempDir(), "bad.ttf")
	_ = os.WriteFile(bad, []byte("not a font"), 0o600)
	if err := a.useFontFile(bad); err == nil {
		t.Error("a non-font must be refused")
	}
	if err := a.useFontFile(filepath.Join(t.TempDir(), "missing.ttf")); err == nil {
		t.Error("a missing file must be refused")
	}
}

func testGtxLabel(a *App) {
	gtx := testGtx(300, 100)
	a.mono(chatSize, a.col.Fg, "hello").Layout(gtx)
}

func TestSharingFormRoundTrip(t *testing.T) {
	a := demoApp(t)
	f := &a.settings.share
	f.load(core.SharingSettings{})
	if s := f.settings(); s.UploadService != "" || s.JirafeauServer != "" {
		t.Errorf("an untouched blank form stays blank: %+v", s)
	}
	f.service = 1
	f.privatebin.SetText("  https://paste.example.org/  ")
	f.litter.SetText("https://lit.example.org")
	s := f.settings()
	if s.UploadService != "Litterbox" || s.PrivateBinServer == "" || !strings.Contains(s.PrivateBinServer, "paste.example.org") {
		t.Errorf("settings = %+v", s)
	}
	if err := core.ValidateSharing(s); err != nil {
		t.Errorf("valid settings rejected: %v", err)
	}
	f.load(s)
	if f.service != 1 || f.litter.Text() != "https://lit.example.org" {
		t.Errorf("reload: service %d litter %q", f.service, f.litter.Text())
	}
	// A bad server is reported in the settings note and nothing is saved.
	f.privatebin.SetText("http://insecure.example.org")
	a.saveSharingForm()
	if !strings.Contains(a.settings.note, "PrivateBin server") {
		t.Errorf("note = %q", a.settings.note)
	}
}
