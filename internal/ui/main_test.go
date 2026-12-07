package ui

import (
	"fmt"
	"os"
	"testing"

	"github.com/rnocx/irkki/internal/core"
)

// Keep the real Irkki configuration out of simulated desktop sessions.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "irkki-ui-tests-*")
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
