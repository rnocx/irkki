//go:build cgo && !ci

package main

import "github.com/rnocx/irkki/internal/gioui"

const desktopAvailable = true

func runGUI() error {
	return gioui.Run()
}
