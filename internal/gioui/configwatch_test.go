//go:build cgo && !ci

package gioui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/core"
)

func watchApp(t *testing.T) (*App, string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("AppData", dir)
	a := demoApp(t)
	a.mgr.Persist = true
	path, err := core.ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := core.UpdateConfig(func(c *core.Config) error { c.Theme = defaultTheme(); return nil }); err != nil {
		t.Fatal(err)
	}
	a.startConfigWatch()
	t.Cleanup(func() { core.OnConfigWrite(nil) })
	return a, path
}

func TestHandEditIsReloaded(t *testing.T) {
	a, path := watchApp(t)
	if a.checkConfig(path) {
		t.Fatal("untouched file was applied")
	}
	data, _ := os.ReadFile(path)
	edited := "highlight_keywords = [\"deploy\"]\nignore_rules = [\"spam!*@*\"]\n" + string(data) + "\n[desktop]\nfont_size = 17\nhide_link_previews = true\nplain_chat = true\n"
	if err := os.WriteFile(path, []byte(edited), 0600); err != nil {
		t.Fatal(err)
	}
	if !a.checkConfig(path) {
		t.Fatal("hand edit was not applied")
	}
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if a.reloads != 1 || a.fontSize() != 17 || a.linkPreviews || !a.plainChat {
		t.Errorf("reloads=%d font=%d previews=%v plain=%v", a.reloads, a.fontSize(), a.linkPreviews, a.plainChat)
	}
	if got := a.mgr.Prefs.HighlightWords; len(got) != 1 || got[0] != "deploy" {
		t.Errorf("highlight words %q", got)
	}
	if got := a.mgr.Prefs.IgnoreRules; len(got) != 1 || got[0] != "spam!*@*" {
		t.Errorf("ignore rules %q", got)
	}
}

func TestOwnSaveIsNotReapplied(t *testing.T) {
	a, path := watchApp(t)
	a.mgr.Lock()
	a.saveDesktop(func(d *core.DesktopSettings) { d.HideTimestamps = true })
	a.mgr.Unlock()
	a.saves.wait()
	// The save changed the file, but it is ours: nothing to apply, and
	// polling again does not loop.
	for i := 0; i < 3; i++ {
		if a.checkConfig(path) {
			t.Fatalf("own save applied on poll %d", i)
		}
	}
	a.mgr.Lock()
	n := a.reloads
	a.mgr.Unlock()
	if n != 0 {
		t.Errorf("reloads = %d", n)
	}
	// A real edit after our save still comes through, once.
	data, _ := os.ReadFile(path)
	if err := os.WriteFile(path, []byte(strings.Replace(string(data), "hide_timestamps = true", "hide_timestamps = false", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	if !a.checkConfig(path) || a.checkConfig(path) {
		t.Error("edit after a save should apply exactly once")
	}
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if a.hideStamps || a.reloads != 1 {
		t.Errorf("hideStamps=%v reloads=%d", a.hideStamps, a.reloads)
	}
}

func TestBrokenEditKeepsSettings(t *testing.T) {
	a, path := watchApp(t)
	if err := os.WriteFile(path, []byte("[desktop\nfont_size = "), 0600); err != nil {
		t.Fatal(err)
	}
	if a.checkConfig(path) {
		t.Error("broken file applied")
	}
	if a.checkConfig(path) {
		t.Error("broken file retried without a change")
	}
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if a.reloads != 0 {
		t.Errorf("reloads = %d", a.reloads)
	}
}

func TestConfigCommand(t *testing.T) {
	a, path := watchApp(t)
	var opened string
	old := openFile
	openFile = func(p string) error { opened = p; return nil }
	t.Cleanup(func() { openFile = old })
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.submit("/config path")
	if opened != "" {
		t.Error("/config path opened the file")
	}
	a.submit("/config")
	if opened != path {
		t.Errorf("opened %q, want %q", opened, path)
	}
	if filepath.Base(path) != "config.toml" {
		t.Error(path)
	}
}
