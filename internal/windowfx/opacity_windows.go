//go:build windows && !ci

package windowfx

import (
	"fmt"
	"fyne.io/fyne/v2/driver"
	"syscall"
)

var user32 = syscall.NewLazyDLL("user32.dll")
var getStyle = user32.NewProc("GetWindowLongPtrW")
var setStyle = user32.NewProc("SetWindowLongPtrW")
var setAlpha = user32.NewProc("SetLayeredWindowAttributes")

func supports(ctx any) bool { c, ok := ctx.(driver.WindowsWindowContext); return ok && c.HWND != 0 }
func apply(ctx any, value float64) error {
	c, ok := ctx.(driver.WindowsWindowContext)
	if !ok || c.HWND == 0 {
		return ErrUnsupported
	}
	index := int32(-20)
	style, _, _ := getStyle.Call(c.HWND, uintptr(index))
	if value >= .999 {
		setStyle.Call(c.HWND, uintptr(index), style&^0x80000)
		return nil
	}
	setStyle.Call(c.HWND, uintptr(index), style|0x80000)
	result, _, err := setAlpha.Call(c.HWND, 0, uintptr(value*255), 2)
	if result == 0 {
		return fmt.Errorf("cannot set window opacity: %v", err)
	}
	return nil
}
