//go:build windows && !ci

package windowfx

import (
	"syscall"
	"unsafe"
)

func wallpaperPath(any) (string, error) {
	buffer := make([]uint16, 32768)
	proc := user32.NewProc("SystemParametersInfoW")
	ok, _, err := proc.Call(0x0073, uintptr(len(buffer)), uintptr(unsafe.Pointer(&buffer[0])), 0)
	if ok == 0 {
		return "", err
	}
	path := syscall.UTF16ToString(buffer)
	if path == "" {
		return "", ErrUnsupported
	}
	return path, nil
}
