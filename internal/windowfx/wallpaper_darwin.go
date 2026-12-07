//go:build darwin && cgo && !ci

package windowfx

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
static char *irkkiWallpaper(uintptr_t handle){
 NSWindow *window=(NSWindow *)(void *)handle;
 NSScreen *screen=window ? [window screen] : [NSScreen mainScreen];
 NSURL *url=[[NSWorkspace sharedWorkspace] desktopImageURLForScreen:screen];
 if(!url || ![url isFileURL]) return NULL;
 return strdup([[url path] UTF8String]);
}
*/
import "C"
import (
	"fyne.io/fyne/v2/driver"
	"unsafe"
)

func wallpaperPath(ctx any) (string, error) {
	c, ok := ctx.(driver.MacWindowContext)
	if !ok {
		return "", ErrUnsupported
	}
	path := C.irkkiWallpaper(C.uintptr_t(c.NSWindow))
	if path == nil {
		return "", ErrUnsupported
	}
	defer C.free(unsafe.Pointer(path))
	return C.GoString(path), nil
}
