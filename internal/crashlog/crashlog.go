// Package crashlog makes a fatal Go panic leave a report behind. A desktop
// launch has no terminal to show the stack, so the next start can show what
// the last run recorded. It has no user-interface dependencies.
package crashlog

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
)

// Limit is how much of a report Excerpt returns.
const Limit = 8000

var file *os.File

// Start makes Go write the stack of a fatal panic to crash.log in Irkki's
// config folder. It returns what the previous run left in that file (empty if
// it exited normally) and the file's path. The old report is kept as
// crash.log.1.
func Start() (previous, path string) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", ""
	}
	return StartIn(filepath.Join(dir, "irkki"))
}

// StartIn is Start with an explicit folder, for tests.
func StartIn(dir string) (previous, path string) {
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
	if file != nil {
		file.Close()
	}
	file = f
	return previous, path
}

// Excerpt cuts a report to a size a window can show, saying where the rest is.
func Excerpt(report, path string) string {
	if len(report) > Limit {
		report = report[:Limit] + "\n... (cut, the full report is in " + path + ".1)"
	}
	return report
}
