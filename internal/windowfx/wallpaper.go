package windowfx

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver"
)

func Wallpaper(w fyne.Window) (string, error) {
	native, ok := w.(driver.NativeWindow)
	if !ok {
		return "", ErrUnsupported
	}
	var path string
	var err error
	native.RunNative(func(ctx any) { path, err = wallpaperPath(ctx) })
	return path, err
}
