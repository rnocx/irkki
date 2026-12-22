//go:build !linux && !darwin && !windows

package wallpaper

// Desktop is not available on this platform.
func Desktop() (string, error) { return "", ErrUnsupported }
