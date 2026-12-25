//go:build cgo && !ci

package gioui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/gpu/headless"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/showcase"
)

// fontFrame draws the demo with some extra chat lines, sidebar entry and input
// text, and returns the path of the picture. It skips where there is no GPU.
func fontFrame(t *testing.T, dir, name string, system, wide bool, extra []string) string {
	t.Helper()
	a, err := New(Options{Demo: true})
	if err != nil {
		t.Fatal(err)
	}
	if system {
		a.useSystemFonts()
	}
	a.mgr.Lock()
	n, _ := a.currentBuffer()
	for _, line := range extra {
		n.State.Buffer(a.sel.name).Add(core.Entry{Text: line, At: showcase.At(59, 0)})
	}
	if wide {
		n.Open("さくら")
		a.input.SetText("入力欄 한글 🎉")
	}
	a.mgr.Unlock()
	path := filepath.Join(dir, name)
	writeFrame(t, a, image.Pt(1280, 800), path)
	a.saves.wait()
	return path
}

// TestSystemFontsKeepBundledFirst draws text the bundled fonts cover, symbols
// included, with and without the system fallback. The pictures have to match
// pixel for pixel. Set IRKKI_FONT_SHOTS to also write a CJK and emoji picture
// there to look at.
func TestSystemFontsKeepBundledFirst(t *testing.T) {
	if testing.Short() {
		t.Skip("scans the system fonts")
	}
	probe, err := headless.NewWindow(1, 1)
	if err != nil {
		t.Skip("no GPU to draw with:", err)
	}
	probe.Release()
	dir := t.TempDir()
	out := os.Getenv("IRKKI_FONT_SHOTS")
	for _, env := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME"} {
		t.Setenv(env, dir)
	}
	oldNow := demoNow
	demoNow = func() time.Time { return showcase.At(60, 0) }
	t.Cleanup(func() { demoNow = oldNow })

	latin := []string{"<alex> plain latin: fi -> != >= ✓ ✕ → ← ↑ ↓ • … € ½ ☺ ♥ ★ ▸ ▾ λ Ω Ж",
		"<mira> \x02bold\x02 and \x1ditalic\x1d text"}
	read := func(path string) *image.RGBA {
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		img, err := png.Decode(f)
		if err != nil {
			t.Fatal(err)
		}
		return img.(*image.RGBA)
	}
	off := read(fontFrame(t, pick(out, dir), "off.png", false, false, latin))
	on := read(fontFrame(t, pick(out, dir), "on.png", true, false, latin))
	diff := image.Rectangle{}
	for y := range off.Rect.Dy() {
		for x := range off.Rect.Dx() {
			if off.RGBAAt(x, y) != on.RGBAAt(x, y) {
				diff = diff.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	if !diff.Empty() {
		t.Errorf("system fonts changed text the bundled fonts cover, within %v", diff)
	}
	if out != "" {
		cjk := []string{"<alex> 日本語テスト: こんにちは、世界。カタカナ 漢字", "<mira> 한국어 안녕하세요 · 中文测试", "<alex> emoji 🎉 😀 👍 🇫🇮 👩‍💻 ❤️"}
		fontFrame(t, out, "cjk-system.png", true, true, cjk)
		fontFrame(t, out, "cjk-bundled.png", false, true, cjk)
	}
}

func pick(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
