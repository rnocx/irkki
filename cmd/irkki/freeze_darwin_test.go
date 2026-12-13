package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFreezeWatchAllowsWakeGraceAndRearmsOnRecovery(t *testing.T) {
	var watch freezeWatch
	now := time.Now()
	beat := now.UnixNano()
	check := func(want bool) {
		t.Helper()
		if got := watch.stalled(now, beat); got != want {
			t.Fatalf("stalled after %s since last UI heartbeat = %t, want %t",
				now.Sub(time.Unix(0, beat)), got, want)
		}
	}
	check(false)
	now = now.Add(time.Hour)
	check(false)
	for elapsed := freezeCheckInterval; elapsed <= freezeTimeout; elapsed += freezeCheckInterval {
		now = now.Add(freezeCheckInterval)
		check(elapsed == freezeTimeout)
	}
	now = now.Add(freezeCheckInterval)
	check(false)

	beat = now.UnixNano()
	check(false)
	for elapsed := freezeCheckInterval; elapsed <= freezeTimeout; elapsed += freezeCheckInterval {
		now = now.Add(freezeCheckInterval)
		check(elapsed == freezeTimeout)
	}
}

func TestFreezeReportPublishesGoStacksBeforeNativeSampling(t *testing.T) {
	path := filepath.Join(t.TempDir(), "freeze.log")
	if err := os.WriteFile(path, []byte("previous report"), 0o644); err != nil {
		t.Fatal(err)
	}
	sample := func(output io.Writer) error {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if text := string(data); !strings.Contains(text, "Go goroutine stacks") ||
			!strings.Contains(text, "runtime/pprof") || strings.Contains(text, "previous report") {
			t.Fatalf("expected the new Go stacks before the native sample, got %q", text)
		}
		if _, err := io.WriteString(output, "native sampler output\n"); err != nil {
			t.Fatal(err)
		}
		return errors.New("test permission denied")
	}
	if err := writeFreezeReport(path, "test stall", time.Now(), sample); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("report permissions = %o, want 600", mode)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"Reason: test stall", "Last UI heartbeat:", "native sampler output", "Native sample unavailable: test permission denied"} {
		if !strings.Contains(string(data), line) {
			t.Errorf("report missing %q", line)
		}
	}
}
