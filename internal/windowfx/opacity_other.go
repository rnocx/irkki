//go:build ci || (!darwin && !windows && !linux) || (!cgo && !windows)

package windowfx

func supports(any) bool        { return false }
func apply(any, float64) error { return ErrUnsupported }
