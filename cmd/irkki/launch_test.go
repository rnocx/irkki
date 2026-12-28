package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestShouldUseGUI(t *testing.T) {
	tests := []struct {
		name               string
		forceTUI, forceGUI bool
		env                launchEnvironment
		want               bool
	}{
		{name: "terminal defaults to TUI", env: launchEnvironment{desktopBuilt: true, terminal: true}},
		{name: "no terminal defaults to GUI", env: launchEnvironment{desktopBuilt: true}, want: true},
		{name: "app bundle defaults to GUI", env: launchEnvironment{desktopBuilt: true, terminal: true, fromDesktop: true}, want: true},
		{name: "Explorer console defaults to GUI", env: launchEnvironment{desktopBuilt: true, terminal: true, fromDesktop: true}, want: true},
		{name: "explicit TUI in app", forceTUI: true, env: launchEnvironment{desktopBuilt: true, fromDesktop: true}},
		{name: "explicit GUI in terminal", forceGUI: true, env: launchEnvironment{desktopBuilt: true, terminal: true}, want: true},
		{name: "terminal-only build without terminal", env: launchEnvironment{}},
		{name: "terminal-only build from desktop", env: launchEnvironment{fromDesktop: true}},
		{name: "explicit GUI still reports unsupported build", forceGUI: true, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := shouldUseGUI(tt.forceTUI, tt.forceGUI, tt.env); got != tt.want {
				t.Fatalf("GUI=%t, want %t", got, tt.want)
			}
		})
	}
}

func TestAppBundleExecutable(t *testing.T) {
	for _, tt := range []struct {
		name, path string
		want       bool
	}{
		{"release app", "/Applications/Irkki.app/Contents/MacOS/irkki", true},
		{"app with spaces", "/Users/me/My Apps/Irkki.app/Contents/MacOS/Irkki", true},
		{"loose binary", "/usr/local/bin/irkki", false},
		{"ordinary folder", "/tmp/Irkki/Contents/MacOS/irkki", false},
		{"resource binary", "/Applications/Irkki.app/Contents/Resources/irkki", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := appBundleExecutable(tt.path); got != tt.want {
				t.Fatalf("app bundle=%t, want %t", got, tt.want)
			}
		})
	}
}

func TestMacOSLauncherDefaultsToGUIAndHonorsExplicitFlags(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("macOS installer requires a POSIX shell")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	root := t.TempDir()
	binary := filepath.Join(root, "fixture")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\"\n"), 0755); err != nil {
		t.Fatal(err)
	}
	// Signing is tested on the real build separately. This fixture checks the
	// packaged launcher and its argument handling on any Unix CI runner.
	tools := filepath.Join(root, "tools")
	if err := os.Mkdir(tools, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tools, "codesign"), []byte("#!/bin/sh\nexit 0\n"), 0755); err != nil {
		t.Fatal(err)
	}
	apps := filepath.Join(root, "Apps with spaces")
	command := exec.CommandContext(ctx, "sh", "../../scripts/install.sh", "--binary", binary, "--apps", apps)
	command.Env = append(os.Environ(), "IRKKI_INSTALL_OS=Darwin", "PATH="+tools+string(os.PathListSeparator)+os.Getenv("PATH"))
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("package app: %v\n%s", err, output)
	}
	launcher := filepath.Join(apps, "Irkki.app", "Contents", "MacOS", "Irkki")
	for _, tt := range []struct {
		name string
		args []string
		want string
	}{
		{name: "default", args: []string{"--version"}, want: "--gui\n--version"},
		{name: "explicit TUI", args: []string{"--tui", "--version"}, want: "--tui\n--version"},
		{name: "explicit GUI", args: []string{"--gui", "--version"}, want: "--gui\n--version"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			output, err := exec.CommandContext(ctx, "sh", append([]string{launcher}, tt.args...)...).CombinedOutput()
			if err != nil {
				t.Fatalf("launcher: %v\n%s", err, output)
			}
			if got := strings.TrimSpace(string(output)); got != tt.want {
				t.Fatalf("arguments=%q, want %q", got, tt.want)
			}
		})
	}
}

func TestMacOSBundleCLILink(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS launch detection")
	}
	if os.Getenv("IRKKI_TEST_CLI_LINK") == "1" {
		if launchedFromDesktop() {
			t.Fatal("CLI link treated as a desktop launch")
		}
		return
	}

	root := t.TempDir()
	dir := filepath.Join(root, "Irkki.app", "Contents", "MacOS")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bundled := filepath.Join(dir, "irkki-bin")
	if output, err := exec.CommandContext(t.Context(), "cp", exe, bundled).CombinedOutput(); err != nil {
		t.Fatalf("stage test executable: %v\n%s", err, output)
	}
	link := filepath.Join(root, "irkki")
	if err := os.Symlink(bundled, link); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), link, "-test.run=^TestMacOSBundleCLILink$")
	cmd.Env = append(os.Environ(), "IRKKI_TEST_CLI_LINK=1")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("run CLI link: %v\n%s", err, output)
	}
}
