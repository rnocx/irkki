//go:build !windows

package sysinfo

import "time"

func windowsMemory() uint64        { return 0 }
func windowsUptime() time.Duration { return 0 }
