package script

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const catalogScript = "--[[irkki\nname = \"demo\"\nversion = \"%s\"\ndescription = \"demo\"\n]]\nirkki.command(\"/demo\", {}, function() end)\n"

// catalogServer serves one script, "demo", at the given version. sum overrides
// the published checksum when not empty.
func catalogServer(t *testing.T, version, sum, path string) *Manager {
	t.Helper()
	body := fmt.Sprintf(catalogScript, version)
	if sum == "" {
		h := sha256.Sum256([]byte(body))
		sum = hex.EncodeToString(h[:])
	}
	if path == "" {
		path = "scripts/demo.lua"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/index.json", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"version":1,"scripts":[{"name":"demo","version":%q,"description":"demo","permissions":[],"hosts":[],"path":%q,"sha256":%q}]}`, version, path, sum)
	})
	mux.HandleFunc("/scripts/demo.lua", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	m := NewManager(t.TempDir(), nil)
	t.Cleanup(m.Close)
	m.CatalogBase = srv.URL
	return m
}

func TestInstallDownloadsChecksAndRefusesOverwrite(t *testing.T) {
	m := catalogServer(t, "1.0", "", "")
	msg, err := m.Install(context.Background(), "demo", false)
	if err != nil || !strings.Contains(msg, "Installed demo 1.0") {
		t.Fatalf("install: %q, %v", msg, err)
	}
	if _, err := os.Stat(filepath.Join(m.Root, "demo.lua")); err != nil {
		t.Fatal(err)
	}
	if l := m.List(); len(l) != 1 || l[0].Loaded {
		t.Fatalf("installing must not load: %+v", l)
	}
	if _, err := m.Install(context.Background(), "demo", false); err == nil || !strings.Contains(err.Error(), "already installed") {
		t.Fatalf("second install: %v", err)
	}
	if msg, err := m.Install(context.Background(), "demo", true); err != nil || !strings.Contains(msg, "up to date") {
		t.Fatalf("update of current: %q, %v", msg, err)
	}
	if _, err := m.Install(context.Background(), "nope", false); err == nil {
		t.Fatal("unknown script installed")
	}
}

func TestInstallRejectsBadChecksumAndPath(t *testing.T) {
	m := catalogServer(t, "1.0", strings.Repeat("0", 64), "")
	if _, err := m.Install(context.Background(), "demo", false); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("bad checksum: %v", err)
	}
	if _, err := os.Stat(filepath.Join(m.Root, "demo.lua")); err == nil {
		t.Fatal("a script that failed its checksum was kept")
	}
	m = catalogServer(t, "1.0", "", "../../etc/passwd")
	if c, err := m.Catalog(context.Background()); err != nil || len(c) != 0 {
		t.Fatalf("path outside scripts/ was listed: %v, %v", c, err)
	}
}

func TestUpdateReplacesInstalledScript(t *testing.T) {
	m := catalogServer(t, "2.0", "", "")
	old := fmt.Sprintf(catalogScript, "1.0")
	if err := os.WriteFile(filepath.Join(m.Root, "demo.lua"), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	up, err := m.Updates(context.Background())
	if err != nil || up["demo"] != "2.0" {
		t.Fatalf("updates: %v, %v", up, err)
	}
	if _, err := m.Install(context.Background(), "demo", true); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(m.Root, "demo.lua"))
	if !strings.Contains(string(b), `version = "2.0"`) {
		t.Fatalf("not updated:\n%s", b)
	}
}

func TestListShowsOnlineAndLocalScripts(t *testing.T) {
	m := catalogServer(t, "2.0", "", "")
	if l := m.List(); len(l) != 0 {
		t.Fatalf("nothing is fetched yet: %+v", l)
	}
	if !m.OnlineStale() {
		t.Fatal("never fetched, so stale")
	}
	if n, err := m.RefreshOnline(context.Background()); err != nil || n != 1 {
		t.Fatalf("refresh: %d, %v", n, err)
	}
	l := m.List()
	if len(l) != 1 || !l[0].Remote || l[0].Source != "Online" || l[0].Version != "2.0" {
		t.Fatalf("online only: %+v", l)
	}
	if err := os.WriteFile(filepath.Join(m.Root, "demo.lua"), []byte(fmt.Sprintf(catalogScript, "1.0")), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(m.Root, "mine.lua"), []byte("-- mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	l = m.List()
	if len(l) != 2 || l[0].Name != "demo" || l[0].Source != "Local" || l[0].Remote || l[0].Latest != "2.0" || l[1].Source != "Local" {
		t.Fatalf("merged: %+v", l)
	}
	if msg, err := m.Upgrade(context.Background()); err != nil || !strings.Contains(msg, "Upgraded demo 2.0") {
		t.Fatalf("upgrade: %q, %v", msg, err)
	}
	if l = m.List(); l[0].Latest != "" {
		t.Fatalf("still outdated: %+v", l[0])
	}
}

func TestSourceReadsInstalledAndOnlineScripts(t *testing.T) {
	m := catalogServer(t, "1.0", "", "")
	online, err := m.Source(context.Background(), "demo")
	if err != nil || !online.Online || online.Version != "1.0" || !strings.Contains(online.Text, `irkki.command("/demo"`) {
		t.Fatalf("online source: %+v, %v", online, err)
	}
	if _, err := os.Stat(filepath.Join(m.Root, "demo.lua")); err == nil {
		t.Fatal("reading an online script installed it")
	}
	if _, err := m.Install(context.Background(), "demo", false); err != nil {
		t.Fatal(err)
	}
	local, err := m.Source(context.Background(), "demo")
	if err != nil || local.Online || local.Path != filepath.Join(m.Root, "demo.lua") || local.Text != online.Text {
		t.Fatalf("installed source: %+v, %v", local, err)
	}
	if _, err := m.Source(context.Background(), "nope"); err == nil {
		t.Fatal("an unknown script has no source")
	}
	if _, err := m.Source(context.Background(), "../demo"); err == nil {
		t.Fatal("a path was accepted as a script name")
	}
}

func TestSourceRefusesOnlineCodeThatFailsItsChecksum(t *testing.T) {
	m := catalogServer(t, "1.0", strings.Repeat("0", 64), "")
	if s, err := m.Source(context.Background(), "demo"); err == nil || !strings.Contains(err.Error(), "checksum") || s.Text != "" {
		t.Fatalf("unchecked code was shown: %+v, %v", s, err)
	}
}

func TestSourceOfAFolderScriptShowsItsEntryFile(t *testing.T) {
	m := NewManager(t.TempDir(), nil)
	t.Cleanup(m.Close)
	dir := filepath.Join(m.Root, "big")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	body := "-- entry\n"
	if err := os.WriteFile(filepath.Join(dir, "init.lua"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "script.toml"), []byte("name = \"big\"\nversion = \"2\"\ndescription = \"d\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := m.Source(context.Background(), "big")
	if err != nil || !s.Folder || s.Text != body || s.Version != "2" {
		t.Fatalf("folder source: %+v, %v", s, err)
	}
}
