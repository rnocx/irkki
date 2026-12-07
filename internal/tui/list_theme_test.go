package tui

import (
	"testing"

	"github.com/gdamore/tcell/v2"
)

// The classic settings hub is a list inside a dialog frame. Its rows must sit on the
// same background as the empty space beside them. tview's list defaults give
// the text a black background of its own, which showed as a dark band.
func TestClassicSettingsHubRowsShareTheDialogBackground(t *testing.T) {
	for _, themeBackground := range []bool{false, true} {
		a := newApp()
		t.Cleanup(a.cancel)
		a.visual.ThemeBackground = themeBackground
		a.settingsClassicHub()

		screen := tcell.NewSimulationScreen("UTF-8")
		if err := screen.Init(); err != nil {
			t.Fatal(err)
		}
		screen.SetSize(120, 40)
		a.pages.SetRect(0, 0, 120, 40)
		a.pages.Draw(screen)
		screen.Show()
		cells, width, height := screen.GetContents()

		found := false
		for y := 0; y < height && !found; y++ {
			for x := 0; x+5 < width && !found; x++ {
				word := ""
				for i := 0; i < 5; i++ {
					if r := cells[y*width+x+i].Runes; len(r) > 0 {
						word += string(r[0])
					}
				}
				if word != "Close" {
					continue
				}
				found = true
				// Ten cells on is still inside the 64-wide dialog and past the text.
				text, blank := bgOf(cells[y*width+x]), bgOf(cells[y*width+x+10])
				if text != blank {
					t.Fatalf("themeBackground=%v: row text background %v differs from dialog background %v", themeBackground, text, blank)
				}
			}
		}
		if !found {
			t.Fatalf("themeBackground=%v: Close row not drawn", themeBackground)
		}
	}
}

func bgOf(c tcell.SimCell) tcell.Color {
	_, bg, _ := c.Style.Decompose()
	return bg
}
