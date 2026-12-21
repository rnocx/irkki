//go:build darwin

package wallpaper

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Desktop asks System Events for the picture of the current desktop.
func Desktop() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "osascript", "-e", `tell application "System Events" to get picture of current desktop`).Output()
	if err != nil {
		return "", ErrUnsupported
	}
	path := strings.TrimSpace(string(out))
	if !filepath.IsAbs(path) {
		return "", ErrUnsupported
	}
	return path, nil
}
