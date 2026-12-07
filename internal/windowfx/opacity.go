// Package windowfx implements optional native window effects without changing
// the opacity of individual widgets or sending platform details into the UI.
package windowfx

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver"
	"math"
)

func Clamp(value float64) float64 {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 1
	}
	return max(.4, min(1, value))
}
func Supported(w fyne.Window) bool {
	native, ok := w.(driver.NativeWindow)
	if !ok {
		return false
	}
	supported := false
	native.RunNative(func(ctx any) { supported = supports(ctx) })
	return supported
}
func Apply(w fyne.Window, value float64) error {
	native, ok := w.(driver.NativeWindow)
	if !ok {
		return ErrUnsupported
	}
	var err error
	native.RunNative(func(ctx any) { err = apply(ctx, Clamp(value)) })
	return err
}
