package openurl

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestFileCommand(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(file, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	for goos, want := range map[string][]string{
		"darwin":  {"open", "--", file},
		"linux":   {"xdg-open", file},
		"windows": {"rundll32", "url.dll,FileProtocolHandler", file},
	} {
		cmd, err := fileCommand(goos, file)
		if err != nil {
			t.Fatalf("%s: %v", goos, err)
		}
		if !reflect.DeepEqual(cmd.Args, want) {
			t.Errorf("%s: args %q, want %q", goos, cmd.Args, want)
		}
	}
	for _, bad := range []string{"config.toml", dir, filepath.Join(dir, "missing"), file + "\n--x"} {
		if _, err := fileCommand("linux", bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestEditorCommand(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(file, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	for goos, want := range map[string][]string{
		"darwin": {"open", "-t", "--", file},
		"linux":  {"xdg-open", file},
	} {
		cmd, err := editorCommand(goos, file)
		if err != nil || !reflect.DeepEqual(cmd.Args, want) {
			t.Errorf("%s: %v, %v", goos, cmd, err)
		}
	}
}
