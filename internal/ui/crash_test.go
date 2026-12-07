package ui

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
)

func TestStartCrashLogReturnsAndKeepsThePreviousReport(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Cleanup(func() {
		debug.SetCrashOutput(nil, debug.CrashOptions{})
		if crashFile != nil {
			crashFile.Close()
			crashFile = nil
		}
	})

	previous, path := StartCrashLog()
	if previous != "" || path == "" {
		t.Fatalf("first start: previous=%q path=%q", previous, path)
	}
	if err := os.WriteFile(path, []byte("panic: boom\n\ngoroutine 1 [running]:\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	previous, path = StartCrashLog()
	if !strings.HasPrefix(previous, "panic: boom") {
		t.Fatalf("previous = %q", previous)
	}
	if info, err := os.Stat(path); err != nil || info.Size() != 0 {
		t.Errorf("crash.log should be empty for the new run: %v %v", info, err)
	}
	kept, err := os.ReadFile(path + ".1")
	if err != nil || !strings.HasPrefix(string(kept), "panic: boom") {
		t.Errorf("crash.log.1 = %q, %v", kept, err)
	}

	// A clean exit leaves nothing to report.
	if previous, _ = StartCrashLog(); previous != "" {
		t.Errorf("empty file reported as a crash: %q", previous)
	}
}

func TestShowCrashReportIgnoresAnEmptyReport(t *testing.T) {
	s, v, _, _ := scriptFixture(t, nil)
	_ = v
	ShowCrashReport(s.w, "  \n", "x")
	ShowCrashReport(s.w, "panic: boom\n"+strings.Repeat("frame\n", 3000), "/tmp/crash.log")
}
