package sysinfo

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var kernel32 = windows.NewLazySystemDLL("kernel32.dll")
var memoryStatus = kernel32.NewProc("GlobalMemoryStatusEx")
var tickCount = kernel32.NewProc("GetTickCount64")

func windowsMemory() uint64 {
	var status struct {
		Length, Load                                       uint32
		TotalPhys, AvailPhys, TotalPageFile, AvailPageFile uint64
		TotalVirtual, AvailVirtual, AvailExtendedVirtual   uint64
	}
	status.Length = uint32(unsafe.Sizeof(status))
	ok, _, _ := memoryStatus.Call(uintptr(unsafe.Pointer(&status)))
	if ok == 0 {
		return 0
	}
	return status.TotalPhys
}

func windowsUptime() time.Duration {
	lo, hi, _ := tickCount.Call()
	ms := uint64(lo)
	if unsafe.Sizeof(lo) == 4 {
		ms |= uint64(hi) << 32
	}
	return time.Duration(ms) * time.Millisecond
}
