//go:build !cgo || ci

package main

import "errors"

const desktopAvailable = false

func runGUI() error {
	return errors.New("irkki: this build has no desktop interface (built without cgo or with -tags ci)")
}
