//go:build darwin && cgo && !ci

package gioui

/*
#cgo LDFLAGS: -framework ApplicationServices -framework IOKit -framework CoreFoundation

#include <ApplicationServices/ApplicationServices.h>
#include <IOKit/pwr_mgt/IOPMLib.h>

// irkkiActiveDisplays counts the displays that are awake, attached and not
// mirrored slaves (CGGetActiveDisplayList leaves sleeping displays out).
static int irkkiActiveDisplays(void) {
	uint32_t n = 0;
	if (CGGetActiveDisplayList(0, NULL, &n) != kCGErrorSuccess) {
		return 0;
	}
	return (int)n;
}

// irkkiWakeDisplay declares user activity, which wakes a display that sleeps
// because of idle time or a closed lid on external power. It cannot wake a
// display that is switched off or unplugged.
static void irkkiWakeDisplay(void) {
	static IOPMAssertionID id = kIOPMNullAssertionID;
	IOPMAssertionDeclareUserActivity(CFSTR("Irkki is opening its window"), kIOPMUserActiveLocal, &id);
}
*/
import "C"

import (
	"log"
	"time"
)

// displayGate is the wait Run and the benchmark do before the window exists.
func displayGate() error {
	return displayWait{
		active:   func() int { return int(C.irkkiActiveDisplays()) },
		wake:     func() { C.irkkiWakeDisplay() },
		timeout:  60 * time.Second,
		interval: 500 * time.Millisecond,
		logf:     log.Printf,
	}.waitForDisplay()
}
