//go:build cgo && !ci

package gioui

import (
	"errors"
	"os"
	"testing"

	"github.com/rnocx/irkki/internal/core"
)

func TestSettingsMenu(t *testing.T) {
	a := demoApp(t)
	a.openSettingsMenu()
	var got []string
	for _, it := range a.menu.items {
		got = append(got, it.label)
	}
	want := []string{"Settings…", "Catch up channels…", "Open config file"}
	if len(got) != len(want) {
		t.Fatalf("items = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("items = %v", got)
		}
	}
	a.menu.items[0].run()
	if !a.settings.open {
		t.Error("Settings… did not open settings")
	}
	a.closeSettings()
	a.menu.items[1].run()
	if a.dlg == nil {
		t.Error("Catch up channels… opened no dialog")
	}
}

func TestOpenConfigFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("AppData", dir)
	a := demoApp(t)

	var opened string
	var fail error
	defer func(f func(string, func(error)) error) { openInEditor = f }(openInEditor)
	openInEditor = func(path string, _ func(error)) error { opened = path; return fail }

	path, err := core.ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	a.openConfigFile()
	if opened != path {
		t.Fatalf("opened %q, want %q", opened, path)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("config file not created: %v", err)
	}
	// An existing file is left as it is, even one that does not parse.
	if err := os.WriteFile(path, []byte("not = [toml"), 0o600); err != nil {
		t.Fatal(err)
	}
	fail = errors.New("no editor")
	a.openConfigFile()
	if data, _ := os.ReadFile(path); string(data) != "not = [toml" {
		t.Errorf("file rewritten: %q", data)
	}
	if a.flash != "Could not open the config file: no editor" {
		t.Errorf("flash = %q", a.flash)
	}
}
