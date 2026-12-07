package ui

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

var crashFile *os.File

const crashReportLimit = 8000

// StartCrashLog makes Go write the stack of a fatal panic to crash.log in
// Irkki's config folder, since a desktop launch has no terminal to show it.
// It returns what the previous run left in that file, empty if it exited
// normally, along with the file's path. The old report is kept as crash.log.1.
func StartCrashLog() (previous, path string) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", ""
	}
	dir = filepath.Join(dir, "irkki")
	if os.MkdirAll(dir, 0o700) != nil {
		return "", ""
	}
	path = filepath.Join(dir, "crash.log")
	if old, err := os.ReadFile(path); err == nil && len(strings.TrimSpace(string(old))) > 0 {
		previous = string(old)
		_ = os.WriteFile(path+".1", old, 0o600)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return previous, path
	}
	if debug.SetCrashOutput(f, debug.CrashOptions{}) != nil {
		f.Close()
		return previous, path
	}
	if crashFile != nil {
		crashFile.Close()
	}
	crashFile = f
	return previous, path
}

// ShowCrashReport tells the user the last run ended in a crash and shows the
// trace so it can be copied into a bug report.
func ShowCrashReport(w fyne.Window, report, path string) {
	if strings.TrimSpace(report) == "" {
		return
	}
	if len(report) > crashReportLimit {
		report = report[:crashReportLimit] + "\n... (cut, the full report is in " + path + ".1)"
	}
	text := widget.NewMultiLineEntry()
	text.TextStyle = fyne.TextStyle{Monospace: true}
	text.SetText(report)
	text.Wrapping = fyne.TextWrapOff
	note := widget.NewLabel("Irkki closed unexpectedly last time. This is what it recorded.\nSaved to " + path + ".1")
	note.Wrapping = fyne.TextWrapWord
	copyButton := widget.NewButton("Copy", func() { w.Clipboard().SetContent(report) })
	d := dialog.NewCustom("Irkki crashed", "Close", container.NewBorder(note, copyButton, nil, nil, text), w)
	d.Resize(fyne.NewSize(720, 460))
	d.Show()
}
