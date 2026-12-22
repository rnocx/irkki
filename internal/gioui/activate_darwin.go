//go:build darwin && cgo && !ci

package gioui

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit

#import <AppKit/AppKit.h>
#import <dispatch/dispatch.h>

// irkkiActivate gives a process that was not started from an app bundle (a
// bare binary run from a shell) a Dock icon and brings its windows forward.
// AppKit wants this on the main thread, so it is queued there. Inside an app
// bundle the policy is already Regular and the calls change nothing.
static void irkkiActivate(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		[NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
		[[NSRunningApplication currentApplication]
			activateWithOptions:(NSApplicationActivateAllWindows | NSApplicationActivateIgnoringOtherApps)];
		for (NSWindow *w in [NSApp windows]) {
			[w makeKeyAndOrderFront:nil];
		}
	});
}
*/
import "C"

// activateApp makes the app a regular, frontmost application. See
// irkkiActivate.
func activateApp() { C.irkkiActivate() }
