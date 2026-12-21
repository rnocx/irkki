# Draft upstream report: macOS panic when no display is active

Not submitted anywhere. Target: the Gio mailing list / issue tracker (`~eliasnaur/gio` on sourcehut).

## Title

app (macOS): `runtime/cgo: misuse of an invalid Handle` panic when creating a window while no display is active

## Affected

`gioui.org` v0.10.3, and `main` as of e415f0533582 (2026-12-16, v0.10.4-0.20261216103207), which has the same code. macOS 27.4 on Apple silicon, external display asleep, no internal display (desktop Mac).

## Stack

```
panic: runtime/cgo: misuse of an invalid Handle
runtime/cgo.Handle.Value  handle.go:130
gioui.org/app.windowFor   gioui.org@v0.10.3/app/os_macos.go:392
gioui.org/app.gio_onDestroy(0x0)   os_macos.go:996
gioui.org/app._Cfunc_CFRelease
gioui.org/app.(*window).init.func3   os_macos.go:1087
gioui.org/app.newWindow.func1        os_macos.go:1043
gioui.org/app.osMain / app.Main
```

## Minimal reproduction

```go
package main

import (
	"gioui.org/app"
)

func main() {
	go func() {
		w := new(app.Window)
		w.Option(app.Title("x"))
		for {
			w.Event()
		}
	}()
	app.Main()
}
```

1. On a Mac whose only display can sleep, run `pmset displaysleepnow`.
2. Within the display-sleep period launch the program from a remote shell (`ssh`) or with a launcher that starts it while the display is off.
3. The process panics before the first frame. With a display awake it runs normally.

## Root cause

`window.init` (`app/os_macos.go`):

```go
view := C.gio_createView(...)
...
dl, err := newDisplayLink(func() { ... })
w.displayLink = dl
if err != nil {
	C.CFRelease(view)      // (1)
	return err
}
C.gio_viewSetHandle(view, C.uintptr_t(cgo.NewHandle(w)))   // (2)
```

`newDisplayLink` returns an error when `gio_createDisplayLink` returns 0, which happens when `CVDisplayLinkCreateWithActiveCGDisplays` fails because there is no active display. At (1) the view is released before (2) has stored a handle in it. The view's `-dealloc` (`os_macos.m`) calls `gio_onDestroy(self.handle)` unconditionally, and `handle` is still 0, so `windowFor(0)` calls `cgo.Handle(0).Value()`, which panics. The panic is raised on the main thread inside a cgo callback, so the application cannot recover from it, and `newWindow`'s `DestroyEvent{Err: err}` path is never reached.

## Suggested fix

Either of these (the first is the smaller):

1. Make the destroy callback tolerate an unset handle:

   ```go
   //export gio_onDestroy
   func gio_onDestroy(h C.uintptr_t) {
   	if h == 0 {
   		return // the view never got a window (init failed)
   	}
   	...
   ```

   `-dealloc` in `os_macos.m` can equally skip the call when `self.handle == 0`.

2. In `init`, store the handle before anything can fail, or create the display link after `gio_viewSetHandle` and release the view with the handle set, taking care that `gio_onDestroy` then handles a nil `w.displayLink` (`w.displayLink.Close()` is already called unconditionally there, so it needs a nil check too).

With either change `newWindow` reports `DestroyEvent{Err: errors.New("app: failed to create display link")}` and the program can retry or exit cleanly.

## Workaround in Irkki

Irkki waits for `CGGetActiveDisplayList` to report a display (and declares user activity to wake it) before it creates the window; see `internal/gioui/display.go`. That leaves a small window of time between the check and window creation in which the display can still go away.

## Not verified here

The analysis comes from reading the v0.10.3 and `main` sources; it was written on Linux and has not been reproduced on a Mac by us.
