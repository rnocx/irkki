//go:build linux && cgo && !ci

package windowfx

import (
	"context"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func wallpaperPath(any) (string, error) {
	for _, key := range []string{"picture-uri-dark", "picture-uri", "picture-filename"} {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		out, err := exec.CommandContext(ctx, "gsettings", "get", "org.gnome.desktop.background", key).Output()
		cancel()
		if err != nil {
			continue
		}
		value := strings.Trim(strings.TrimSpace(string(out)), "'\"")
		if u, err := url.Parse(value); err == nil && u.Scheme == "file" {
			return u.Path, nil
		}
		if filepath.IsAbs(value) {
			return value, nil
		}
	}
	path := filepath.Join(os.Getenv("HOME"), ".config", "plasma-org.kde.plasma.desktop-appletsrc")
	data, _ := os.ReadFile(path)
	for _, line := range strings.Split(string(data), "\n") {
		if value, ok := strings.CutPrefix(strings.TrimSpace(line), "Image="); ok {
			u, err := url.Parse(value)
			if err == nil && u.Scheme == "file" {
				return u.Path, nil
			}
			if filepath.IsAbs(value) {
				return value, nil
			}
		}
	}
	return "", ErrUnsupported
}
