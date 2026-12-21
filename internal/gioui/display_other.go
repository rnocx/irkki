//go:build !darwin && cgo && !ci

package gioui

// displayGate is a no-op away from macOS: X11 and Wayland report a missing
// display as an error from Gio instead of panicking.
func displayGate() error { return nil }
