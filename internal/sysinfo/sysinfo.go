// Package sysinfo builds the one-line machine summary behind /sysinfo. It
// reports only hardware and OS details, never a hostname, user name or address.
package sysinfo

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Summary returns "OS: ... | CPU: ... | GPU: ... | RAM: ... | Uptime: ...", leaving out
// any part the platform can't tell us.
func Summary() string {
	parts := []string{"OS: " + osName()}
	if cpu := cpuName(); cpu != "" {
		parts = append(parts, "CPU: "+cpu)
	}
	if gpu := gpuName(); gpu != "" {
		parts = append(parts, "GPU: "+gpu)
	}
	if mem := memTotal(); mem > 0 {
		parts = append(parts, "RAM: "+FormatBytes(mem))
	}
	if up := uptime(); up > 0 {
		parts = append(parts, "Uptime: "+FormatDuration(up))
	}
	return strings.Join(parts, " | ")
}

func run(name string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func readFile(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(b)
}

func osName() string {
	arch := runtime.GOARCH
	switch runtime.GOOS {
	case "darwin":
		if v := run("sw_vers", "-productVersion"); v != "" {
			return "macOS " + v + " (" + arch + ")"
		}
	case "linux":
		if name := OSRelease(readFile("/etc/os-release")); name != "" {
			return name + " (" + arch + ")"
		}
	case "windows":
		if v := WindowsVersion(run("cmd", "/c", "ver")); v != "" {
			return "Windows " + v + " (" + arch + ")"
		}
	}
	return runtime.GOOS + " (" + arch + ")"
}

func cpuName() string {
	var name string
	switch runtime.GOOS {
	case "darwin":
		name = run("sysctl", "-n", "machdep.cpu.brand_string")
	case "linux":
		name = CPUInfo(readFile("/proc/cpuinfo"))
	case "windows":
		name = strings.TrimSpace(os.Getenv("PROCESSOR_IDENTIFIER"))
	}
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return fmt.Sprintf("%d logical CPUs", runtime.NumCPU())
	}
	return fmt.Sprintf("%s (%d logical CPUs)", name, runtime.NumCPU())
}

func memTotal() uint64 {
	switch runtime.GOOS {
	case "darwin":
		n, _ := strconv.ParseUint(run("sysctl", "-n", "hw.memsize"), 10, 64)
		return n
	case "windows":
		return windowsMemory()
	case "linux":
		return MemInfo(readFile("/proc/meminfo"))
	}
	return 0
}

func uptime() time.Duration {
	switch runtime.GOOS {
	case "darwin":
		return BootTime(run("sysctl", "-n", "kern.boottime"), time.Now())
	case "windows":
		return windowsUptime()
	case "linux":
		return ProcUptime(readFile("/proc/uptime"))
	}
	return 0
}

// OSRelease extracts PRETTY_NAME from /etc/os-release content.
func OSRelease(s string) string {
	for _, line := range strings.Split(s, "\n") {
		if v, ok := strings.CutPrefix(line, "PRETTY_NAME="); ok {
			return strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return ""
}

// CPUInfo extracts the first "model name" from /proc/cpuinfo content.
func CPUInfo(s string) string {
	for _, line := range strings.Split(s, "\n") {
		if k, v, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(k) == "model name" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// MemInfo returns MemTotal from /proc/meminfo content, in bytes.
func MemInfo(s string) uint64 {
	for _, line := range strings.Split(s, "\n") {
		if rest, ok := strings.CutPrefix(line, "MemTotal:"); ok {
			f := strings.Fields(rest)
			if len(f) > 0 {
				n, _ := strconv.ParseUint(f[0], 10, 64)
				return n * 1024
			}
		}
	}
	return 0
}

// ProcUptime parses /proc/uptime content.
func ProcUptime(s string) time.Duration {
	f := strings.Fields(s)
	if len(f) == 0 {
		return 0
	}
	secs, err := strconv.ParseFloat(f[0], 64)
	if err != nil || secs < 0 {
		return 0
	}
	return time.Duration(secs * float64(time.Second))
}

var bootSec = regexp.MustCompile(`sec\s*=\s*(\d+)`)

// BootTime turns macOS "kern.boottime" output into an uptime as of now.
func BootTime(s string, now time.Time) time.Duration {
	m := bootSec.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	secs, _ := strconv.ParseInt(m[1], 10, 64)
	if secs <= 0 {
		return 0
	}
	d := now.Sub(time.Unix(secs, 0))
	if d < 0 {
		return 0
	}
	return d
}

var winVer = regexp.MustCompile(`\d+\.\d+\.\d+(\.\d+)?`)

// WindowsVersion pulls the version number out of `cmd /c ver` output.
func WindowsVersion(s string) string { return winVer.FindString(s) }

// FormatBytes renders a byte count as GiB or MiB.
func FormatBytes(n uint64) string {
	const gib = 1 << 30
	if n >= gib {
		return fmt.Sprintf("%.1f GiB", float64(n)/gib)
	}
	return fmt.Sprintf("%d MiB", n>>20)
}

// FormatDuration renders an uptime like "3d 4h 12m".
func FormatDuration(d time.Duration) string {
	m := int(d.Minutes())
	days, hours, mins := m/1440, m/60%24, m%60
	switch {
	case days > 0:
		return fmt.Sprintf("%dd %dh %dm", days, hours, mins)
	case hours > 0:
		return fmt.Sprintf("%dh %dm", hours, mins)
	}
	return fmt.Sprintf("%dm", mins)
}
