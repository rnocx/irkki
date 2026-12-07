package core

import (
	"os"
	"strings"
	"testing"
)

func TestDebugLogRotatesDuringTracingAndOnStartup(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	path, err := DebugEnable()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(DebugDisable)
	for range 6 {
		Debugf("%s", strings.Repeat("x", 1<<20))
	}
	for _, name := range []string{path, path + ".1"} {
		info, err := os.Stat(name)
		if err != nil || info.Size() > maxDebugBytes {
			t.Fatalf("unbounded log %s: %v", name, err)
		}
	}
	DebugDisable()
	if err := os.WriteFile(path, []byte(strings.Repeat("x", maxDebugBytes+1)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := DebugEnable(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() >= maxDebugBytes {
		t.Fatalf("oversized log not rotated: %v", err)
	}
}
