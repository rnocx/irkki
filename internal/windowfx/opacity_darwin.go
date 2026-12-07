//go:build darwin && cgo && !ci

package windowfx

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>
#include <stdint.h>
static void irkkiOpacity(uintptr_t handle, double value) {
 NSWindow *window = (NSWindow *)(void *)handle;
 [window setOpaque:(value >= 0.999)];
 [window setAlphaValue:value];
}
*/
import "C"
import "fyne.io/fyne/v2/driver"

func supports(ctx any) bool { c, ok := ctx.(driver.MacWindowContext); return ok && c.NSWindow != 0 }
func apply(ctx any, value float64) error {
	c, ok := ctx.(driver.MacWindowContext)
	if !ok || c.NSWindow == 0 {
		return ErrUnsupported
	}
	C.irkkiOpacity(C.uintptr_t(c.NSWindow), C.double(value))
	return nil
}
