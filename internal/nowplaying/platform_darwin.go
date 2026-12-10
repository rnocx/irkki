package nowplaying

import (
	"context"
	_ "embed"
	"os/exec"
)

// macOS exposes other apps' metadata through private MediaRemote classes.
// Query via the system interpreter; direct calls are restricted on newer macOS.
// API background: https://github.com/ungive/mediaremote-adapter#useful-links
//
//go:embed darwin.js
var macQuery string

func readPlatform(ctx context.Context) (*Track, error) {
	return queryCommand(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", macQuery)
}

func configureCommand(cmd *exec.Cmd) {}
