package sysinfo

import (
	"strings"
	"testing"
	"time"
)

func TestParsers(t *testing.T) {
	if got := OSRelease("NAME=Debian\nPRETTY_NAME=\"Debian GNU/Linux 12 (bookworm)\"\n"); got != "Debian GNU/Linux 12 (bookworm)" {
		t.Errorf("os-release: %q", got)
	}
	if got := CPUInfo("processor\t: 0\nmodel name\t: AMD Ryzen 7 5800X\n"); got != "AMD Ryzen 7 5800X" {
		t.Errorf("cpuinfo: %q", got)
	}
	if got := MemInfo("MemTotal:       16384000 kB\nMemFree: 1 kB\n"); got != 16384000*1024 {
		t.Errorf("meminfo: %d", got)
	}
	if got := ProcUptime("3600.55 7000.10\n"); got < time.Hour || got > time.Hour+time.Second {
		t.Errorf("uptime: %v", got)
	}
	now := time.Unix(1_000_000+90*60, 0)
	if got := BootTime("{ sec = 1000000, usec = 123 } Mon Jan 1", now); got != 90*time.Minute {
		t.Errorf("boottime: %v", got)
	}
	if got := WindowsVersion("\r\nMicrosoft Windows [Version 10.0.22631.4037]\r\n"); got != "10.0.22631.4037" {
		t.Errorf("windows: %q", got)
	}
}

func TestFormatting(t *testing.T) {
	if got := FormatBytes(16 << 30); got != "16.0 GiB" {
		t.Error(got)
	}
	if got := FormatBytes(512 << 20); got != "512 MiB" {
		t.Error(got)
	}
	if got := FormatDuration(3*24*time.Hour + 4*time.Hour + 12*time.Minute); got != "3d 4h 12m" {
		t.Error(got)
	}
	if got := FormatDuration(5 * time.Minute); got != "5m" {
		t.Error(got)
	}
}

func TestSummaryHasNoIdentity(t *testing.T) {
	s := Summary()
	t.Log(s)
	if !strings.HasPrefix(s, "OS: ") || strings.ContainsAny(s, "\r\n") {
		t.Errorf("bad summary %q", s)
	}
}
