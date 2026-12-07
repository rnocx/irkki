package tui

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
)

// Never read or modify the user's profiles, appearance, or keybindings in tests.
func TestMain(m *testing.M) {
	// Set the suite's timezone before tests start background timers and writers.
	time.Local = time.UTC
	dir, err := os.MkdirTemp("", "irkki-tui-tests-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, key := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "AppData"} {
		if err := os.Setenv(key, dir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	code := m.Run()
	core.CloseHistory()
	os.RemoveAll(dir)
	os.Exit(code)
}
