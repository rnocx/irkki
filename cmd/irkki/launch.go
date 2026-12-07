package main

import (
	"path/filepath"
	"strings"
)

type launchEnvironment struct {
	desktopBuilt bool
	terminal     bool
	fromDesktop  bool
}

func shouldUseGUI(forceTUI, forceGUI bool, env launchEnvironment) bool {
	if forceGUI {
		return true
	}
	if forceTUI {
		return false
	}
	return env.desktopBuilt && (env.fromDesktop || !env.terminal)
}

func appBundleExecutable(executable string) bool {
	macOS := filepath.Dir(executable)
	contents := filepath.Dir(macOS)
	bundle := filepath.Dir(contents)
	return filepath.Base(macOS) == "MacOS" && filepath.Base(contents) == "Contents" && strings.HasSuffix(strings.ToLower(bundle), ".app")
}
