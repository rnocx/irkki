package ui

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"
	"github.com/rnocx/irkki/internal/version"
)

func TestSettingsShowsRunningClientVersion(t *testing.T) {
	v := featureView(t)
	v.showSettings()
	found := false
	visitWidgets(v.w.Canvas().Overlays().Top(), func(o fyne.CanvasObject) {
		if label, ok := o.(*widget.Label); ok && label.Text == version.Get().String() {
			found = true
			if !label.Visible() || label.Wrapping != fyne.TextWrapWord {
				t.Error("version details must remain visible without truncation")
			}
		}
	})
	if !found {
		t.Fatal("Settings omitted the running client's version")
	}
}
