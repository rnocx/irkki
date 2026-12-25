//go:build gui && cgo && !ci

package main

import (
	"github.com/rnocx/irkki/internal/bench"
	"github.com/rnocx/irkki/internal/crashlog"
	"github.com/rnocx/irkki/internal/gioui"
)

const desktopAvailable = true

func runGUI() error {
	if out := bench.Output(); out != "" {
		return gioui.RunBench(out) // hidden benchmark; never touches the user's configuration
	}
	// A desktop launch has no terminal, so a crash is written to crash.log and
	// shown on the next start.
	report, path := crashlog.Start()
	return gioui.Run(gioui.Options{CrashReport: report, CrashPath: path})
}
