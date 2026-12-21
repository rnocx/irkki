package script

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// DefaultCatalogBase is where the official scripts live: index.json and
// scripts/<name>.lua in the irkki-scripts repository.
const DefaultCatalogBase = "https://raw.githubusercontent.com/rnocx/irkki-scripts/main/"

const (
	maxIndexSize  = 1 << 20
	maxScriptSize = 256 << 10
	catalogTime   = 20 * time.Second
)

// CatalogEntry is one official script as listed in index.json.
type CatalogEntry struct {
	Name         string   `json:"name"`
	Version      string   `json:"version"`
	Description  string   `json:"description"`
	Permissions  []string `json:"permissions"`
	Dependencies []string `json:"dependencies"`
	Hosts        []string `json:"hosts"`
	Path         string   `json:"path"`
	SHA256       string   `json:"sha256"`
}

func (m *Manager) catalogBase() string {
	base := m.CatalogBase
	if base == "" {
		base = DefaultCatalogBase
	}
	if !strings.HasSuffix(base, "/") {
		base += "/"
	}
	return base
}

func (m *Manager) fetch(ctx context.Context, url string, limit int64) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, catalogTime)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, errors.New("cannot reach the script repository")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the script repository answered HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, errors.New("the script repository did not finish answering")
	}
	if int64(len(data)) > limit {
		return nil, errors.New("the script repository sent more than expected")
	}
	return data, nil
}

// Catalog lists the official scripts. Entries that do not look right are
// dropped, so a bad index cannot name a path outside scripts/.
func (m *Manager) Catalog(ctx context.Context) ([]CatalogEntry, error) {
	data, err := m.fetch(ctx, m.catalogBase()+"index.json", maxIndexSize)
	if err != nil {
		return nil, err
	}
	var index struct {
		Version int            `json:"version"`
		Scripts []CatalogEntry `json:"scripts"`
	}
	if err := json.Unmarshal(data, &index); err != nil || index.Version != 1 {
		return nil, errors.New("the script index is not in a format this Irkki understands")
	}
	var out []CatalogEntry
	for _, e := range index.Scripts {
		if ValidName(e.Name) && e.Path == "scripts/"+e.Name+".lua" && len(e.SHA256) == 64 && len(e.Description) <= 300 && len(e.Version) <= 32 {
			out = append(out, e)
		}
	}
	return out, nil
}

// Install downloads an official script into the scripts folder. It is checked
// against the index (hash and permissions) and has to parse before it is kept.
// Installing never loads or approves anything. With update set, the script must
// already be installed and is replaced in place, and reloaded if it was loaded.
// The returned text says what happened.
func (m *Manager) Install(ctx context.Context, name string, update bool) (string, error) {
	if !ValidName(name) {
		return "", fmt.Errorf("invalid script name %q", name)
	}
	catalog, err := m.Catalog(ctx)
	if err != nil {
		return "", err
	}
	return m.installFrom(ctx, name, update, catalog)
}

func (m *Manager) installFrom(ctx context.Context, name string, update bool, catalog []CatalogEntry) (string, error) {
	var entry *CatalogEntry
	for i := range catalog {
		if catalog[i].Name == name {
			entry = &catalog[i]
		}
	}
	if entry == nil {
		return "", fmt.Errorf("no official script called %q (try /script available)", name)
	}
	installed, findErr := find(m.Root, name)
	have := findErr == nil
	switch {
	case have && !update:
		return "", fmt.Errorf("%s is already installed (version %s); use /script update %s", name, installed.header.Version, name)
	case !have && update:
		return "", fmt.Errorf("%s is not installed; use /script install %s", name, name)
	case have && installed.dir != "":
		return "", fmt.Errorf("%s is a folder script; update it by hand", name)
	}
	if have && installed.header.Version == entry.Version {
		return fmt.Sprintf("%s is up to date (version %s)", name, entry.Version), nil
	}
	data, err := m.fetch(ctx, m.catalogBase()+entry.Path, maxScriptSize)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != strings.ToLower(entry.SHA256) {
		return "", fmt.Errorf("%s does not match its published checksum; nothing was installed", name)
	}
	h, err := parseBlock(data)
	if err == nil && h.Name == "" {
		err = errors.New("no --[[irkki header")
	}
	if err == nil && h.Name != name {
		err = fmt.Errorf("header name %q does not match", h.Name)
	}
	if err == nil {
		err = h.Validate()
	}
	if err == nil && (!sameSet(h.Dependencies, entry.Dependencies) || !sameSet(h.Permissions, entry.Permissions) || h.Version != entry.Version) {
		err = errors.New("its header disagrees with the index")
	}
	if err != nil {
		return "", fmt.Errorf("%s was rejected: %w", name, err)
	}
	if err := m.checkDependencies(h); err != nil {
		return "", err
	}
	path := filepath.Join(m.Root, name+".lua")
	if have {
		path = installed.entry
	}
	if err := writeAtomic(path, data); err != nil {
		return "", err
	}
	m.mu.Lock()
	_, loaded := m.loaded[name]
	m.mu.Unlock()
	if have && loaded {
		if err := m.Reload(name); err != nil {
			return "", fmt.Errorf("updated %s to %s, but reloading it failed: %w", name, entry.Version, err)
		}
		return fmt.Sprintf("Updated %s to %s and reloaded it", name, entry.Version), nil
	}
	if have {
		return fmt.Sprintf("Updated %s to %s", name, entry.Version), nil
	}
	return fmt.Sprintf("Installed %s %s. Load it with /script load %s", name, entry.Version, name), nil
}

// Updates reports the installed official scripts whose published version
// differs from the installed one, as name -> published version.
func (m *Manager) Updates(ctx context.Context) (map[string]string, error) {
	catalog, err := m.Catalog(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, e := range catalog {
		if src, err := find(m.Root, e.Name); err == nil && src.dir == "" && src.header.Version != e.Version {
			out[e.Name] = e.Version
		}
	}
	return out, nil
}

func sameSet(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".install-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Chmod(0o600)
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// onlineTTL is how long a fetched list is trusted before opening the Scripts
// list fetches it again.
const onlineTTL = 10 * time.Minute

// RefreshOnline fetches the list of official scripts so List can show them next
// to the local ones. A failure is remembered, so the list can say why nothing
// online is shown, and is not retried until the list is stale again.
func (m *Manager) RefreshOnline(ctx context.Context) (int, error) {
	catalog, err := m.Catalog(ctx)
	m.omu.Lock()
	defer m.omu.Unlock()
	m.onlineAt = time.Now()
	if err != nil {
		m.online, m.onlineErr = nil, err.Error()
		return 0, err
	}
	m.online, m.onlineErr = catalog, ""
	return len(catalog), nil
}

// OnlineStale reports whether the online list was never fetched or is old.
func (m *Manager) OnlineStale() bool {
	m.omu.Lock()
	defer m.omu.Unlock()
	return !m.Offline && time.Since(m.onlineAt) > onlineTTL
}

// OnlineError is why the last fetch of the online list failed, or "".
func (m *Manager) OnlineError() string {
	m.omu.Lock()
	defer m.omu.Unlock()
	return m.onlineErr
}

// Upgrade updates every installed official script that has a newer published
// version, and says what it did.
func (m *Manager) Upgrade(ctx context.Context) (string, error) {
	if _, err := m.RefreshOnline(ctx); err != nil {
		return "", err
	}
	updates, err := m.Updates(ctx)
	if err != nil {
		return "", err
	}
	if len(updates) == 0 {
		return "All installed official scripts are up to date", nil
	}
	names := make([]string, 0, len(updates))
	for n := range updates {
		names = append(names, n)
	}
	slices.Sort(names)
	var done []string
	for _, n := range names {
		if _, err := m.Install(ctx, n, true); err != nil {
			return "", fmt.Errorf("upgraded %d, then %s failed: %w", len(done), n, err)
		}
		done = append(done, n+" "+updates[n])
	}
	_, _ = m.RefreshOnline(ctx)
	return "Upgraded " + strings.Join(done, ", "), nil
}
