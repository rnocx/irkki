//go:build cgo && !ci

package main

import (
	_ "embed"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"github.com/rnocx/irkki/internal/ui"
)

// icon.png is rendered from packaging/irkki.svg by packaging/mkicons.go.
//
//go:embed icon.png
var icon []byte

const desktopAvailable = true

func runGUI() error {
	crash, crashPath := ui.StartCrashLog()
	a := app.NewWithID("local.irkki.irc")
	a.SetIcon(fyne.NewStaticResource("irkki.png", icon))
	w := ui.NewShared(a)
	ui.ShowCrashReport(w, crash, crashPath)
	stopFreezeDiagnostics := startFreezeDiagnostics(a)
	defer stopFreezeDiagnostics()
	w.ShowAndRun()
	return nil
}
