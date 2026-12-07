package ui

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/test"
)

func TestFilePickerOpensWithoutPanickingAtAnyWindowSize(t *testing.T) {
	for _, size := range []fyne.Size{fyne.NewSize(1600, 1000), fyne.NewSize(500, 300)} {
		w := test.NewWindow(nil)
		w.Resize(size)
		picker := dialog.NewFileOpen(func(fyne.URIReadCloser, error) {}, w)
		showFilePicker(picker, w)
		picker.Hide()
		w.Close()
	}
}
