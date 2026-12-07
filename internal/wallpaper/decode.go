package wallpaper

import (
	"context"
	"errors"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

func Load(path string) ([]color.NRGBA, error) {
	colors, err := Colors(path)
	if err == nil || runtime.GOOS != "darwin" || errors.Is(err, ErrSizeLimit) || os.IsNotExist(err) || os.IsPermission(err) {
		return colors, err
	}
	temp, createErr := os.MkdirTemp("", "irkki-wallpaper-")
	if createErr != nil {
		return nil, err
	}
	defer os.RemoveAll(temp)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output := filepath.Join(temp, "sample.png")
	if convertErr := exec.CommandContext(ctx, "sips", "-s", "format", "png", "-Z", "256", path, "--out", output).Run(); convertErr != nil {
		return nil, err
	}
	return Colors(output)
}
