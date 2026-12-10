//go:build !darwin && !linux && !windows

package nowplaying

import (
	"context"
	"errors"
)

func readPlatform(context.Context) (*Track, error) {
	return nil, errors.New("now playing is supported on macOS, Linux and Windows")
}
