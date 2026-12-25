package crashlog

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
)

func TestPreviousReportIsKeptAndTruncated(t *testing.T) {
	dir := t.TempDir()
	// StartIn keeps crash.log open twice, once here and once in the runtime.
	// Windows cannot remove the folder until both are closed.
	t.Cleanup(func() {
		_ = debug.SetCrashOutput(nil, debug.CrashOptions{})
		if file != nil {
			file.Close()
			file = nil
		}
	})
	path := filepath.Join(dir, "crash.log")
	if err := os.WriteFile(path, []byte("goroutine 1 [running]:\nmain.boom()\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	prev, got := StartIn(dir)
	if got != path || !strings.Contains(prev, "main.boom") {
		t.Fatalf("previous=%q path=%q", prev, got)
	}
	if kept, _ := os.ReadFile(path + ".1"); !strings.Contains(string(kept), "main.boom") {
		t.Error("old report was not kept as crash.log.1")
	}
	// A clean exit leaves an empty file, which is not reported next time.
	if again, _ := StartIn(dir); strings.TrimSpace(again) != "" {
		t.Errorf("a clean run reported a crash: %q", again)
	}
	long := strings.Repeat("x", Limit+10)
	if ex := Excerpt(long, path); !strings.Contains(ex, "crash.log.1") || len(ex) > Limit+300 {
		t.Errorf("excerpt not cut: %d", len(ex))
	}
}
