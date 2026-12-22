//go:build windows

package bench

import "time"

func cpuTimes() (user, sys time.Duration, vol, invol int64) { return }
func peakRSSBytes() int64                                   { return 0 }
func rssBytes() int64                                       { return 0 }
