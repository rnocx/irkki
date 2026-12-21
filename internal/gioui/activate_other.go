//go:build !darwin && cgo && !ci

package gioui

// activateApp is only needed on macOS, where a bare binary has no Dock icon
// and may not come to the front.
func activateApp() {}
