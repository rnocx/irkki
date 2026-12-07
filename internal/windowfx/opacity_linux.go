//go:build linux && cgo && !ci

package windowfx

/*
#cgo pkg-config: x11
#include <X11/Xlib.h>
#include <X11/Xatom.h>
#include <stdint.h>
#include <stdio.h>
static int irkkiOpacityX11(uintptr_t handle, double value, int check) {
 Display *display=XOpenDisplay(NULL);if (!display) return 0;
 char name[64];snprintf(name,sizeof(name),"_NET_WM_CM_S%d",DefaultScreen(display));
 Atom manager=XInternAtom(display,name,False);
 if (XGetSelectionOwner(display,manager)==None){XCloseDisplay(display);return 0;}
 if (!check) {
  Atom property=XInternAtom(display,"_NET_WM_WINDOW_OPACITY",False);
  if (value>=0.999) XDeleteProperty(display,(Window)handle,property);
  else {unsigned long alpha=(unsigned long)(value*4294967295.0);XChangeProperty(display,(Window)handle,property,XA_CARDINAL,32,PropModeReplace,(unsigned char*)&alpha,1);}
  XSync(display,False);
 }
 XCloseDisplay(display);return 1;
}
*/
import "C"
import "fyne.io/fyne/v2/driver"

func supports(ctx any) bool {
	c, ok := ctx.(driver.X11WindowContext)
	return ok && c.WindowHandle != 0 && C.irkkiOpacityX11(C.uintptr_t(c.WindowHandle), 1, 1) != 0
}
func apply(ctx any, value float64) error {
	c, ok := ctx.(driver.X11WindowContext)
	if !ok || c.WindowHandle == 0 {
		return ErrUnsupported
	}
	if C.irkkiOpacityX11(C.uintptr_t(c.WindowHandle), C.double(value), 0) == 0 {
		return ErrUnsupported
	}
	return nil
}
