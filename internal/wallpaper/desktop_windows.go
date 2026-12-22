//go:build windows

package wallpaper

import (
	"syscall"
	"unsafe"
)

var systemParametersInfo = syscall.NewLazyDLL("user32.dll").NewProc("SystemParametersInfoW")

// Desktop reads the wallpaper path with SPI_GETDESKWALLPAPER.
func Desktop() (string, error) {
	buffer := make([]uint16, 32768)
	ok, _, err := systemParametersInfo.Call(0x0073, uintptr(len(buffer)), uintptr(unsafe.Pointer(&buffer[0])), 0)
	if ok == 0 {
		return "", err
	}
	if path := syscall.UTF16ToString(buffer); path != "" {
		return path, nil
	}
	return "", ErrUnsupported
}
