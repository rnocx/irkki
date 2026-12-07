package tui

import (
	"fmt"
	"os"
	"testing"
)

// Never read or modify the user's profiles, appearance, or keybindings in tests.
func TestMain(m *testing.M) {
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
	os.RemoveAll(dir)
	os.Exit(code)
}
