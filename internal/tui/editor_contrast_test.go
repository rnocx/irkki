package tui

import (
	"image/color"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/appearance"
)

func TestTerminalEditorContrast(t *testing.T) {
	for name, p := range appearance.Catalog(nil) {
		a := &app{palette: p}
		a.visual.ThemeBackground = true
		a.visual.Theme = name
		for _, form := range []bool{false, true} {
			in := tview.NewInputField().SetPlaceholder("server")
			bg := p.Background
			if form {
				bg = p.Selection
				a.themePrimitive(tview.NewForm().AddFormItem(in))
			} else {
				a.themePrimitive(in)
			}
			for _, style := range []tcell.Style{in.GetFieldStyle(), in.GetPlaceholderStyle()} {
				fg, actualBG, _ := style.Decompose()
				r, g, b := fg.RGB()
				if actualBG != tc(bg) || appearance.Contrast(color.NRGBA{uint8(r), uint8(g), uint8(b), 255}, bg) < 4.5 {
					t.Errorf("%s form=%v: got %v on %v, expected readable text on %v", name, form, fg, actualBG, tc(bg))
				}
			}
		}
	}
}
