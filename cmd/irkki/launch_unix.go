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
	executable, err := os.Executable()
	return err == nil && appBundleExecutable(executable)
}
