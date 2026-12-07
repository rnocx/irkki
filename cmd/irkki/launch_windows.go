package main

import (
	"syscall"
	"unsafe"
)

var consoleProcessList = syscall.NewLazyDLL("kernel32.dll").NewProc("GetConsoleProcessList")

func launchedFromDesktop() bool {
	// Explorer gives a console executable a new console containing only itself.
	// A shell launch shares the console with that shell. If this API fails,
	// ordinary terminal detection decides; explicit flags always take precedence.
	var processes [2]uint32
	count, _, _ := consoleProcessList.Call(uintptr(unsafe.Pointer(&processes[0])), uintptr(len(processes)))
	return count == 1
}
