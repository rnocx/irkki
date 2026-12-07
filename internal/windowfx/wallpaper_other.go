//go:build ci || (!darwin && !windows && !linux) || (!cgo && !windows)

package windowfx

func wallpaperPath(any) (string, error) { return "", ErrUnsupported }
