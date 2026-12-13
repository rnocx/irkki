//go:build !darwin && cgo && !ci

package main

import "fyne.io/fyne/v2"

func startFreezeDiagnostics(fyne.App) func() { return func() {} }
