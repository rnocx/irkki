package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gofrs/flock"
)

func TestConfigTOMLRoundTripOmitsSecrets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	want := Config{
		Version:           1,
		BindHost:          "192.0.2.10",
		HighlightKeywords: []string{"release", "incident"},
		Profiles:          []Profile{{ID: "libera", Name: "Libera", Backend: "irc", Address: "irc.example:6697", SSHSecret: "secret", RelayTOTP: "totp"}},
		Theme:             ThemeSettings{Name: "Irkki", SplitRatio: 50},
	}
	if err := saveConfigAt(path, want); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "secret") || strings.Contains(string(raw), "totp") {
		t.Fatalf("configuration leaked a secret: %s", raw)
	}
	got, err := loadConfigAt(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.BindHost != want.BindHost || len(got.Profiles) != 1 || got.Profiles[0].Name != "Libera" || got.Theme.SplitRatio != 50 {
		t.Fatalf("configuration round trip = %+v", got)
	}
}

func TestAppearanceUpdateSharesRepositoryLock(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	path, err := ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	repo := Repository{path}
	base, err := repo.Merge(nil, []Profile{{ID: "one", Name: "One"}})
	if err != nil {
		t.Fatal(err)
	}
	editing, release := make(chan struct{}), make(chan struct{})
	done := make(chan error, 3)
	go func() {
		done <- UpdateConfig(func(cfg *Config) error {
			cfg.Theme.Name = "Irkki"
			close(editing)
			<-release
			return nil
		})
	}()
	select {
	case <-editing:
	case err := <-done:
		t.Fatalf("appearance update exited: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("appearance update did not start")
	}
	probe := flock.New(path + ".lock")
	locked, err := probe.TryLock()
	if locked {
		_ = probe.Unlock()
	}
	current := CloneProfiles(base)
	current[0].Address = "irc.example:6697"
	go func() { _, err := repo.Merge(base, current); done <- err }()
	readAt := time.Now().UTC().Truncate(time.Second)
	go func() {
		done <- repo.SaveBufferSettings("one", "", BufferSettings{Read: map[string]time.Time{"#go": readAt}})
	}()
	close(release)
	for range 3 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if err != nil || locked {
		t.Fatalf("appearance did not hold repository lock: acquired=%t, err=%v", locked, err)
	}
	cfg, err := LoadConfig()
	if err != nil || cfg.Theme.Name != "Irkki" || len(cfg.Profiles) != 1 ||
		cfg.Profiles[0].Address != current[0].Address || !cfg.Profiles[0].ReadMarkers["#go"].Equal(readAt) {
		t.Fatalf("concurrent settings lost: %+v, %v", cfg, err)
	}
}

func TestBufferStateLivesInStateFileNotConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	cfg := Config{Version: 1, Profiles: []Profile{{ID: "libera", Name: "Libera", Nick: "me",
		BufferOrder: []string{"#go"}, ClosedBuffers: map[string]bool{"#old": true}, MutedBuffers: map[string]bool{"#loud": true},
		ReadMarkers: map[string]time.Time{"#go": time.Unix(1000, 0).UTC()}}, {ID: "plain", Name: "Plain"}}}
	if err := saveConfigAt(path, cfg); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	for _, key := range []string{"buffer_order", "closed_buffers", "muted_buffers", "read_markers", "hidden_buffers", "network_settings"} {
		if strings.Contains(string(raw), key) {
			t.Fatalf("config.toml still holds %s:\n%s", key, raw)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(path), "state.toml")); err != nil {
		t.Fatal(err)
	}
	got, err := loadConfigAt(path)
	if err != nil {
		t.Fatal(err)
	}
	p := got.Profiles[0]
	if len(p.BufferOrder) != 1 || !p.ClosedBuffers["#old"] || !p.MutedBuffers["#loud"] || !p.ReadMarkers["#go"].Equal(time.Unix(1000, 0)) {
		t.Fatalf("state not restored: %+v", p)
	}
	// An older file that still carries the state keeps it, and moves it on save.
	old := "version = 1\n[[profiles]]\nid = \"x\"\nname = \"X\"\nbuffer_order = [\"#a\"]\n"
	path2 := filepath.Join(t.TempDir(), "config.toml")
	os.WriteFile(path2, []byte(old), 0o600)
	cfg2, _ := loadConfigAt(path2)
	if len(cfg2.Profiles[0].BufferOrder) != 1 {
		t.Fatal("old file lost its state")
	}
	saveConfigAt(path2, cfg2)
	raw2, _ := os.ReadFile(path2)
	if strings.Contains(string(raw2), "buffer_order") {
		t.Fatal("state stayed in config.toml after saving")
	}
}

func TestSessionProfilesMigrateToAPIWithoutTheirToken(t *testing.T) {
	profiles := []Profile{
		{ID: "old", Backend: "injected", Address: "injected-irc.com:443", Password: "session-token", RememberPassword: true, AccountName: "alice"},
		{ID: "new", Backend: "injected-api", Password: "api-token", RememberPassword: true},
		{ID: "relay", Backend: "weechat", Password: "relay-password"},
	}
	migrateSessionProfiles(profiles)
	if p := profiles[0]; p.Backend != "injected-api" || p.Password != "" || p.RememberPassword || p.AccountName != "alice" || p.Address != "injected-irc.com:443" {
		t.Fatalf("migrated profile = %+v", p)
	}
	if p := profiles[1]; p.Password != "api-token" || !p.RememberPassword {
		t.Fatalf("API profile was touched: %+v", p)
	}
	if profiles[2].Backend != "weechat" || profiles[2].Password != "relay-password" {
		t.Fatalf("relay profile was touched: %+v", profiles[2])
	}
	if CredentialKey(Profile{ID: "p", Backend: "injected"}, false) == CredentialKey(Profile{ID: "p", Backend: "injected-api"}, false) {
		t.Fatal("a session token's credential key must not match the API profile's")
	}
}

func TestConnectOnStartRoundTrips(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	cfg := Config{Version: 1, Profiles: []Profile{
		{ID: "a", Name: "Auto", Address: "irc.example:6697", ConnectOnStart: true},
		{ID: "b", Name: "Manual", Address: "irc.example:6697"},
	}}
	if err := saveConfigAt(path, cfg); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	if strings.Count(string(raw), "connect_on_start") != 1 {
		t.Fatalf("only the profile that asks for it writes the key:\n%s", raw)
	}
	got, err := loadConfigAt(path)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Profiles[0].ConnectOnStart || got.Profiles[1].ConnectOnStart {
		t.Fatalf("connect_on_start = %v, %v", got.Profiles[0].ConnectOnStart, got.Profiles[1].ConnectOnStart)
	}
}

func TestWebConfiguration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	for _, tc := range []struct {
		raw  string
		want WebSettings
	}{
		{"version = 1", DefaultWebSettings()},
		{`[web]
https_origin = "https://chat.example"
trust_proxy_ip = true`, WebSettings{Listen: "127.0.0.1", Port: 8080, HTTPSOrigin: "https://chat.example", TrustProxyIP: true}},
		{"[web]\nport = 9000", WebSettings{Listen: "127.0.0.1", Port: 9000}},
		{"[web]\nlisten = \"::1\"", WebSettings{Listen: "::1", Port: 8080}},
		{"[web]\nport = 0", WebSettings{Listen: "127.0.0.1", Port: 0}},
	} {
		if err := os.WriteFile(path, []byte(tc.raw), 0600); err != nil {
			t.Fatal(err)
		}
		cfg, err := loadConfigAt(path)
		if err != nil {
			t.Fatal(err)
		}
		got := DefaultWebSettings()
		if cfg.Web != nil {
			got = *cfg.Web
		}
		if got != tc.want {
			t.Fatalf("%q: got %+v", tc.raw, got)
		}
	}
}
