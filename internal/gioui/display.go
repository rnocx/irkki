package gioui

import (
	"errors"
	"fmt"
	"time"
)

// errNoDisplay is returned when no display became active in time.
var errNoDisplay = errors.New("no active display: wake or connect a display and start Irkki again")

// displayWait describes how to wait for a display to become active. The
// platform functions are injected so the loop can be tested anywhere.
type displayWait struct {
	// active reports how many displays are active (awake and attached).
	active func() int
	// wake asks the system to wake a sleeping display. It may be nil.
	wake     func()
	timeout  time.Duration
	interval time.Duration
	logf     func(format string, args ...any)
	sleep    func(time.Duration)
	now      func() time.Time
}

// waitForDisplay returns nil as soon as one display is active. Otherwise it
// logs once, asks the system to wake the display, and polls until the timeout,
// then returns errNoDisplay.
//
// Why: on macOS, Gio v0.10.3 creates a CVDisplayLink for each window. With no
// active display (the only monitor is asleep or unplugged) that fails, Gio
// releases the half-built view before it has a handle, and the view's dealloc
// calls gio_onDestroy(0), which panics ("misuse of an invalid Handle"). Gio
// cannot be asked to fail cleanly, so the window is not created until a
// display exists. See docs/upstream/gio-displaylink-panic.md.
func (d displayWait) waitForDisplay() error {
	if d.active == nil || d.active() > 0 {
		return nil
	}
	if d.logf == nil {
		d.logf = func(string, ...any) {}
	}
	if d.sleep == nil {
		d.sleep = time.Sleep
	}
	if d.now == nil {
		d.now = time.Now
	}
	d.logf("irkki: no active display; waiting up to %s for one (waking it)", d.timeout)
	deadline := d.now().Add(d.timeout)
	for {
		if d.wake != nil {
			d.wake()
		}
		d.sleep(d.interval)
		if d.active() > 0 {
			d.logf("irkki: display is active; opening the window")
			return nil
		}
		if !d.now().Before(deadline) {
			return fmt.Errorf("irkki: %w (waited %s)", errNoDisplay, d.timeout)
		}
	}
}
