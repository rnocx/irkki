//go:build cgo && !ci

package gioui

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/rnocx/irkki/internal/appearance"
)

func TestHasFormatting(t *testing.T) {
	for in, want := range map[string]bool{"plain": false, "a\x02b": true, "\x0304red": true, "x\x0fy": true, "\x11mono": false, "": false} {
		if got := hasFormatting(in); got != want {
			t.Errorf("hasFormatting(%q) = %v", in, got)
		}
	}
}

func TestFormatPiecesStylesAndColours(t *testing.T) {
	a, _ := newApp()
	base := a.col.Fg
	ps := a.formatPieces("\x02bold\x02 \x0304red\x03 \x16rev\x16 \x0301,00bw\x0f end", base)
	by := map[string]styledPiece{}
	for _, p := range ps {
		by[p.text] = p
	}
	if !by["bold"].style.Bold && !by["bold "].style.Bold {
		t.Errorf("bold missing: %+v", ps)
	}
	var red, rev, bw, end styledPiece
	for _, p := range ps {
		switch {
		case len(p.text) >= 3 && p.text[:3] == "red":
			red = p
		case len(p.text) >= 3 && p.text[:3] == "rev":
			rev = p
		case len(p.text) >= 2 && p.text[:2] == "bw":
			bw = p
		case len(p.text) >= 3 && p.text[:3] == "end":
			end = p
		}
	}
	wantRed, _ := appearance.Color("i04", base, a.palette()).(color.NRGBA)
	if red.fg == base || red.hasBG || red.fg.R < wantRed.R/2 {
		t.Errorf("red piece: %+v want about %v", red, wantRed)
	}
	if !rev.hasBG || rev.bg != base || rev.fg != a.col.Bg {
		t.Errorf("reverse must swap the theme colours: %+v", rev)
	}
	if !bw.hasBG || bw.bg != a.col.ANSI[15] || bw.fg != a.col.ANSI[0] {
		t.Errorf("black on white: %+v", bw)
	}
	if end.style.Bold || end.hasBG || end.fg != base {
		t.Errorf("^O must reset everything: %+v", end)
	}
}

func TestSplitWordsKeepsTrailingSpaceAndChunks(t *testing.T) {
	got := splitWords("ab  cd e")
	if len(got) != 3 || got[0] != "ab  " || got[1] != "cd " || got[2] != "e" {
		t.Errorf("%q", got)
	}
	a, _ := newApp()
	long := ""
	for i := 0; i < 60; i++ {
		long += "x"
	}
	if ps := a.formatPieces("\x02"+long, a.col.Fg); len(ps) != 3 {
		t.Errorf("a 60-rune word must be cut into 3 pieces, got %d", len(ps))
	}
}

func testGtx(w, h int) layout.Context {
	return layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(w, h))}
}

// A formatted line wraps inside its width and is taller than one line when it
// is long; a plain-chat setting would use the selectable label instead.
func TestFormattedTextWrapsWithinWidth(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	text := "\x0304" + strings.Repeat("word ", 40) + "\x03"
	gtx := testGtx(300, 600)
	gtx.Constraints.Min = image.Point{}
	d := a.formattedText(text, a.col.Fg)(gtx)
	if d.Size.X > 300 || d.Size.Y < 2*14 {
		t.Errorf("long formatted line should wrap inside 300px, got %v", d.Size)
	}
	one := a.formattedText("\x02hi\x02", a.col.Fg)(testGtx(300, 600))
	if one.Size.Y >= d.Size.Y {
		t.Errorf("a short line must be shorter than a wrapped one: %v vs %v", one.Size, d.Size)
	}
}

func TestDemoStylesBufferDrawsRichRows(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	n := a.netOf(a.mgr.Network("demo-libera"))
	rich := 0
	for _, e := range n.State.Buffer("#styles").Entries {
		if hasFormatting(splitEntry(e).Body) {
			rich++
		}
	}
	if rich < 4 {
		t.Errorf("demo should hold rich lines, got %d", rich)
	}
}
