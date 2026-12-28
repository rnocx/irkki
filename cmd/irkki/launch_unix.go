//go:build !windows

package main

import (
	"os"
	"runtime"
)

func launchedFromDesktop() bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	// os.Executable can resolve the CLI symlink into Irkki.app. Only the
	// bundle launcher invokes the binary by its path inside the app.
	return appBundleExecutable(os.Args[0])
}
