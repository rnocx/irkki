package core

import (
	"os"
	"path/filepath"
	"testing"
)

// An update must keep to one folder. Reading the settings folder twice let an
// update copy one folder's profiles into another when the environment changed.
func TestLoadConfigFromKeepsToItsFolder(t *testing.T) {
	elsewhere := t.TempDir()
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(key, elsewhere)
	}
	if err := SaveConfig(Config{Profiles: []Profile{{Name: "elsewhere", Address: "irc.example:6697", Nick: "me"}}}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if cfg, err := loadConfigFrom(filepath.Join(dir, "config.toml")); !MissingProfiles(err) || len(cfg.Profiles) != 0 {
		t.Fatal("read from outside the folder", cfg.Profiles, err)
	}
	old := `[{"name":"old","address":"irc.example:6697","nick":"me"}]`
	if err := os.WriteFile(filepath.Join(dir, legacyProfiles), []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadConfigFrom(filepath.Join(dir, "config.toml"))
	if err != nil || len(cfg.Profiles) != 1 || cfg.Profiles[0].Name != "old" {
		t.Fatal(cfg.Profiles, err)
	}
}
