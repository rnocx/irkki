//go:build !unix

package termquery

import "time"

// Query is not available here, so the caller falls back to its own palette.
func Query(time.Duration) (Colors, bool) { return Colors{}, false }
