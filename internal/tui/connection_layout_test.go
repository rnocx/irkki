package tui

import (
	"github.com/gdamore/tcell/v2"
	"strings"
	"testing"
)

func TestConnectionsPrimaryButtonsRemainVisible(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {60, 20}, {80, 16}, {120, 40}} {
		a, _ := workflowFixture(t)
		screen := tcell.NewSimulationScreen("UTF-8")
		if err := screen.Init(); err != nil {
			t.Fatal(err)
		}
		screen.SetSize(size[0], size[1])
		a.connectionDialog()
		a.pages.SetRect(0, 0, size[0], size[1])
		a.pages.Draw(screen)
		var text strings.Builder
		for y := 0; y < size[1]; y++ {
			for x := 0; x < size[0]; x++ {
				r, _, _, _ := screen.GetContent(x, y)
				text.WriteRune(r)
			}
			text.WriteByte('\n')
		}
		for _, label := range []string{"Connect", "Save", "Cancel", "More"} {
			if !strings.Contains(text.String(), label) {
				t.Errorf("%dx%d: missing visible %s\n%s", size[0], size[1], label, text.String())
			}
		}
		screen.Fini()
		a.cancel()
	}
}
