package nowplaying

import (
	"context"
	_ "embed"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

//go:embed windows.ps1
var windowsQuery string

func readPlatform(ctx context.Context) (*Track, error) {
	path := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	return queryCommand(ctx, path, "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", windowsQuery)
}

func configureCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}
