package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
	"math"
	"strings"
	"testing"
)

func TestCompactTranscriptColumnAlignmentAndWrapping(t *testing.T) {
	v := featureView(t)
	v.timestamps = true
	find := func(o fyne.CanvasObject) *ircRowLayout {
		t.Helper()
		c, ok := o.(*fyne.Container)
		if !ok {
			t.Fatal("missing transcript container")
		}
		l, ok := c.Layout.(*ircRowLayout)
		if !ok {
			t.Fatal("missing transcript row layout")
		}
		return l
	}
	short := v.messageRow(chatLine{Author: "Mira", Text: "short message"}).(*messageBox)
	long := v.messageRow(chatLine{Author: "A much longer nickname", Text: strings.Repeat("wrapped message ", 15)}).(*messageBox)
	for _, width := range []float32{620, 320} {
		short.Resize(fyne.NewSize(width, short.MinSize().Height))
		long.Resize(fyne.NewSize(width, long.MinSize().Height))
		a, b := find(short.content), find(long.content)
		if math.Abs(float64(a.body.Position().X-b.body.Position().X)) > .1 {
			t.Fatal("nick length shifted message column")
		}
		if a.timestamp == nil || a.body.Position().X <= a.nick.Position().X {
			t.Fatal("timestamp/nick/body columns overlap")
		}
		if short.MinSize().Height > activeFontSize+8 {
			t.Fatal("single-line chat row is too tall", short.MinSize())
		}
		if b.body.MinSize().Height <= a.body.MinSize().Height {
			t.Fatal("long message did not wrap")
		}
	}
	v.timestamps = false
	noStamp := v.messageRow(chatLine{Author: "Mira", Text: "no timestamp"}).(*messageBox)
	noStamp.Resize(fyne.NewSize(620, noStamp.MinSize().Height))
	if find(noStamp.content).timestamp != nil {
		t.Fatal("timestamp preference lost")
	}
}
func TestDesktopChromeUsesProportionalFontAndThemesComposer(t *testing.T) {
	v := featureView(t)
	mono := theme.DefaultTheme().Font(fyne.TextStyle{Monospace: true})
	v.applyAppearance(themeCatalog(nil)["Catppuccin Latte"], mono, 13)
	th := v.app.Settings().Theme()
	if th.Font(fyne.TextStyle{}) == mono || th.Font(fyne.TextStyle{Monospace: true}) != mono {
		t.Fatal("chat font leaked into desktop chrome")
	}
	for _, surface := range v.surfaces {
		if surface.FillColor != panel {
			t.Fatal("surface retained old palette")
		}
	}
	if v.title.TextStyle.Monospace {
		t.Fatal("heading retained terminal font")
	}
	if v.sendButton.Icon == nil || v.w.MainMenu() == nil {
		t.Fatal("compact icon controls missing")
	}
	v.w.Canvas().Capture()
}
