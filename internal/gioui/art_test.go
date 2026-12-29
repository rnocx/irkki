//go:build cgo && !ci

package gioui

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/core"
)

func TestIRCartRows(t *testing.T) {
	a := testApp(t)
	for _, tc := range []struct {
		raw string
		art bool
	}{
		{"-   ███╗", true}, {"╚═╝", true}, {"▀▄▌▐", true},
		{"-  \x0302,02    \x03", true}, {"\x04ffffff,112233  ", true}, {"\x16   ", true},
		{"\x0301,04black flag\x0304,01▀▄▓▒░  █████", true},
		{"\x0304,01▀▄\u00a0▓░•▐", true},
		{strings.Repeat("\x0304,01.:\x0311,05;;", 5), true},
		{"\x0304,01loading ███", false},
		{"- Message of the Day -", false}, {"progress ███", false}, {"\x0302,03hello  ", false}, {"-    ", false},
	} {
		got := a.artPieces(stripFormatting(tc.raw), tc.raw, a.col.Fg, hasFormatting(tc.raw))
		if (got != nil) != tc.art {
			t.Errorf("%q: art=%t", tc.raw, got != nil)
		}
	}
	raw := "\x0302,02██"
	p := a.artPieces("██", raw, a.col.Fg, true)
	if len(p) != 1 || !p[0].hasBG || p[0].fg != p[0].bg {
		t.Fatalf("art colours changed: %+v", p)
	}
	if a.artPieces("   ", "\x0302,02   ", a.col.Fg, false) != nil {
		t.Error("plain chat restored stripped backgrounds")
	}
}

func TestIRCartGrid(t *testing.T) {
	a := testApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	for _, px := range []int{12, 14, 17} {
		g := testGtx(700, 500)
		g.Metric = scaleMetric(g.Metric, px)
		g.Constraints.Min = image.Point{}
		blocks := strings.Repeat("█", 18)
		stripes := strings.Repeat("\x0302,02 \x0304,04 ", 9)
		grid := func(raw string) image.Point {
			return a.layoutArt(g, a.artPieces(stripFormatting(raw), raw, a.col.Fg, hasFormatting(raw))).Size
		}
		mixed := "\x0301,04black flag\x0311,01▀▄░▒▓█\u200b\u00a0 "
		size := grid(blocks)
		if got := grid(mixed); got != size {
			t.Fatalf("mixed row shifted: %v vs %v", got, size)
		}
		if size.X <= 0 || size.Y <= 0 || grid(stripes) != size {
			t.Fatalf("%d: changing colour shifted columns: %v vs %v", px, size, grid(stripes))
		}
		row := func(raw string) int { return a.layoutLine(g, core.Entry{Text: "- " + raw}, "", 4, nil).Size.Y }
		for _, raw := range []string{blocks, stripes, mixed, "╚════╝"} {
			if h := row(raw); h != size.Y {
				t.Errorf("%d: %q row %d, cell %d", px, raw, h, size.Y)
			}
		}
		if row("ordinary chat") != size.Y+2*g.Dp(1) {
			t.Errorf("%d: ordinary row padding changed", px)
		}
		g.Constraints.Max.X = size.X
		if wrapped := grid(stripes + blocks); wrapped != image.Pt(size.X, 2*size.Y) {
			t.Errorf("%d: wrapped grid %v", px, wrapped)
		}
	}
}

func TestIRCartPalette(t *testing.T) {
	a := testApp(t)
	cat := appearance.Catalog(nil)
	for _, name := range []string{"Catppuccin Mocha", "Catppuccin Latte", "Irkki"} {
		a.setPalette(cat[name])
		raw := "\x0304,01▀\x0305,11▄\x0310,00▓\x04ff8040,08090a█"
		ps := a.artPieces(stripFormatting(raw), raw, a.col.Fg, true)
		want := [][2]color.NRGBA{
			{{255, 0, 0, 255}, {0, 0, 0, 255}},
			{{127, 0, 0, 255}, {0, 255, 255, 255}},
			{{0, 147, 147, 255}, {255, 255, 255, 255}},
			{{255, 128, 64, 255}, {8, 9, 10, 255}},
		}
		if len(ps) != len(want) {
			t.Fatalf("%s: got %d spans", name, len(ps))
		}
		for i, p := range ps {
			if !p.hasBG || p.fg != want[i][0] || p.bg != want[i][1] {
				t.Errorf("%s: span %d: %+v", name, i, p)
			}
		}
		if a.palette() != cat[name] {
			t.Errorf("%s: art changed chat palette", name)
		}
	}
}

func TestIRCartWeeChatANSI(t *testing.T) {
	a := testApp(t)
	// Relay history and live messages carry ANSI rather than mIRC colours.
	raw := "\x1b[91;40m▀▄\x1b[48;2;8;9;10m  \x1b[0m"
	l := splitEntry(core.Entry{ID: "relay:1:2", Text: "<artist> " + raw})
	ps := a.artPieces(stripFormatting(l.Body), l.Body, a.col.Fg, hasFormatting(l.Body))
	if len(ps) != 2 || ps[0].text != "▀▄" || ps[1].text != "  " ||
		!ps[0].hasBG || !ps[1].hasBG || ps[0].fg != appearance.ArtANSI[9] ||
		ps[0].bg != appearance.ArtANSI[0] || ps[1].bg != (color.NRGBA{8, 9, 10, 255}) {
		t.Fatalf("relay art lost colours or whitespace: %+v", ps)
	}
}

func TestServerArtMOTDGrid(t *testing.T) {
	a := testApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	for _, px := range []int{12, 14, 17} {
		g := testGtx(700, 500)
		g.Metric = scaleMetric(g.Metric, px)
		g.Constraints.Min = image.Point{}
		size := a.layoutArt(g, []styledPiece{{text: "█", fg: a.col.Fg}}).Size
		for _, raw := range []string{"  /\\   ", "* |  | *", "<x>  |", "", "   ", "\x0304,01   ", "  ▀▄  "} {
			e := core.Entry{MOTD: true, Text: raw}
			if l := splitEntry(e); l.Body != raw || l.Kind != lineNotice {
				t.Fatal(l)
			}
			if h := a.layoutLine(g, e, "", 8, nil).Size.Y; h != size.Y {
				t.Fatalf("row %q got %d want %d", raw, h, size.Y)
			}
		}
	}
}
