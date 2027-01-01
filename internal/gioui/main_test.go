//go:build cgo && !ci && !noweb

package gioui

import (
	"fmt"
	"os"
	"testing"

	"github.com/rnocx/irkki/internal/core"
)

// TestMain gives the suite folders of its own, and opens the history log there
// before any test can. The log stays open until the process ends, and Windows
// can't delete a test's temporary folder with an open file in it.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "irkki-gioui-tests-*")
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
	core.History()
	code := m.Run()
	core.CloseHistory()
	os.RemoveAll(dir)
	os.Exit(code)
}
