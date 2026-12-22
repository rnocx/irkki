//go:build linux

package wallpaper

import (
	"context"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Desktop returns the path of the current desktop wallpaper: GNOME and its
// relatives through gsettings, KDE Plasma from its applet configuration.
func Desktop() (string, error) {
	for _, key := range []string{"picture-uri-dark", "picture-uri", "picture-filename"} {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		out, err := exec.CommandContext(ctx, "gsettings", "get", "org.gnome.desktop.background", key).Output()
		cancel()
		if err != nil {
			continue
		}
		if p := filePath(strings.Trim(strings.TrimSpace(string(out)), "'\"")); p != "" {
			return p, nil
		}
	}
	data, _ := os.ReadFile(filepath.Join(os.Getenv("HOME"), ".config", "plasma-org.kde.plasma.desktop-appletsrc"))
	for _, line := range strings.Split(string(data), "\n") {
		if value, ok := strings.CutPrefix(strings.TrimSpace(line), "Image="); ok {
			if p := filePath(value); p != "" {
				return p, nil
			}
		}
	}
	return "", ErrUnsupported
}

// filePath turns a file: URL or an absolute path into a path, or "".
func filePath(value string) string {
	if u, err := url.Parse(value); err == nil && u.Scheme == "file" {
		return u.Path
	}
	if filepath.IsAbs(value) {
		return value
	}
	return ""
}
