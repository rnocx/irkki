package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
)

const (
	networkRowHeight = 40  // one line of the list, with its padding
	networkChrome    = 150 // title, button row and margins around the list
)

// networkDialogSize is the size of a network manager for a list of rows inside
// a window of the given size: tall enough for every network up to most of the
// window, and wide enough for the button row.
func networkDialogSize(canvas fyne.Size, rows int, minWidth float32) fyne.Size {
	width := min(max(minWidth, canvas.Width*0.6), max(minWidth, canvas.Width-80))
	height := min(max(float32(rows)*networkRowHeight+networkChrome, 300), max(300, canvas.Height*0.85))
	return fyne.NewSize(width, height)
}

// fitNetworkDialog resizes a network manager to its list. Call it again
// whenever the number of networks changes. The dialog has to be showing.
func fitNetworkDialog(d dialog.Dialog, w fyne.Window, rows int, minWidth float32) {
	d.Resize(networkDialogSize(w.Canvas().Size(), rows, minWidth))
}
