//go:build !gui || !cgo || ci

package main

import "errors"

const desktopAvailable = false

func runGUI() error {
	return errors.New("irkki: this build has no desktop interface. Install irkki-desktop or rebuild with -tags gui and CGO_ENABLED=1 (without -tags ci)")
}
