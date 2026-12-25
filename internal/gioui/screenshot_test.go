//go:build cgo && !ci

package gioui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/showcase"
)

// TestDesktopScreenshots writes the desktop pictures in docs/screenshots. It
// draws the demo with the app's own frame function into an offscreen GPU
// surface, so no window opens and macOS asks for no screen permission.
// scripts/screenshots.sh sets IRKKI_SHOTS to the directory to write into.
func TestDesktopScreenshots(t *testing.T) {
	out := os.Getenv("IRKKI_SHOTS")
	if out == "" {
		t.Skip("set IRKKI_SHOTS to write the desktop screenshots")
	}
	// Keep the user's config, logs and saved passwords out of reach. macOS
	// builds these paths from HOME, Linux from the XDG variables.
	home := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME"} {
		t.Setenv(name, home)
	}
	if path, err := core.ConfigPath(); err != nil || !strings.HasPrefix(path, home) {
		t.Fatalf("config path %q is outside the temporary home: %v", path, err)
	}
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); strings.HasPrefix(name, "IRKKI_GIO_DEMO") {
			t.Setenv(name, "")
		}
	}
	oldNow := demoNow
	demoNow = func() time.Time { return showcase.At(60, 0) }
	t.Cleanup(func() { demoNow = oldNow })

	for file, theme := range map[string]string{"desktop-modern.png": "", "desktop-light.png": "Catppuccin Latte"} {
		a, err := New(Options{Demo: true})
		if err != nil {
			t.Fatal(err)
		}
		if theme != "" {
			a.applyConfig(core.Config{Theme: core.ThemeSettings{Name: theme, ColorNicks: true, ShowTyping: true, CatchUp: true}})
		}
		writeFrame(t, a, image.Pt(1280, 800), filepath.Join(out, file))
		a.saves.wait()
	}
}

func writeFrame(t *testing.T, a *App, size image.Point, path string) {
	t.Helper()
	win, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		t.Fatal(err)
	}
	defer win.Release()
	router := new(input.Router)
	ops := new(op.Ops)
	// A few frames let focus and list scrolling settle.
	for range 8 {
		ops.Reset()
		gtx := layout.Context{Ops: ops, Now: showcase.At(60, 0), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
			Constraints: layout.Exact(size), Source: router.Source()}
		a.mgr.Lock()
		a.frame(gtx)
		a.mgr.Unlock()
		router.Frame(ops)
	}
	if err := win.Frame(ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rectangle{Max: size})
	if err := win.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
