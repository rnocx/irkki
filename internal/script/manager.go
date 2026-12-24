package script

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// Manager owns the scripts folder and the set of loaded scripts.
type Manager struct {
	Root string // <config dir>/irkki/scripts
	// starting is true while LoadEnabled runs. Scripts loaded in that time are
	// held in pendingReady and hear "ready" together at the end. Both are
	// guarded by mu.
	starting     bool
	pendingReady []string
	Limits       Limits
	// Report receives script errors and notices. It is called from any
	// goroutine; the caller must hop to the UI goroutine itself.
	Report func(script, msg string)
	// Host connects scripts to the frontend. Set it before loading scripts.
	Host Host
	// Trace reports completed callbacks without their arguments. Set before loading.
	Trace func(name, event string, err error)
	// Resolve looks up a host for irkki.http. Nil uses the system resolver.
	Resolve func(ctx context.Context, host string) ([]netip.Addr, error)
	// CatalogBase is where the official scripts are published. Empty uses the
	// irkki-scripts repository.
	CatalogBase string
	// Offline stops the Scripts list fetching the online list by itself. Tests
	// set it. /script available still fetches.
	Offline bool

	mu        sync.Mutex
	loaded    map[string]*Script
	order     []string
	approvals map[string]Approval

	omu       sync.Mutex     // guards the three online fields; never held with a fetch in flight
	online    []CatalogEntry // the last official script list
	onlineAt  time.Time
	onlineErr string

	allowAnyPort bool                      // tests only
	cur          atomic.Pointer[[]*Script] // loaded scripts in load order, for dispatch
	qOnce        sync.Once
	queue        chan emitJob
	cmu          sync.RWMutex // guards cmds; never held while a script runs
	cmds         map[string]*cmdEntry
	done         chan struct{}
	closeOnce    sync.Once
}

// NewManager returns a manager for the scripts in root.
func NewManager(root string, report func(script, msg string)) *Manager {
	m := &Manager{Root: root, Limits: DefaultLimits(), Report: report,
		loaded: map[string]*Script{}, approvals: map[string]Approval{}, done: make(chan struct{})}
	m.readApprovals()
	return m
}

// LoadEnabled loads every script in the autoload folder, in name order. It is
// meant to run once at startup. Failures are reported and do not stop the rest.
func (m *Manager) LoadEnabled() {
	names := Autoloaded(m.Root)
	// Every script hears "ready" after the last one is in, so a script can rely
	// on its neighbours' commands and windows existing.
	m.mu.Lock()
	m.starting = true
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		m.starting = false
		pending := m.pendingReady
		m.pendingReady = nil
		m.mu.Unlock()
		for _, n := range pending {
			m.queueReady(n)
		}
	}()
	for _, n := range names {
		if err := m.Load(n); err != nil && m.Report != nil {
			var ae *ApprovalError
			if errors.As(err, &ae) {
				m.Report(n, err.Error()+"; run /script load "+n+" to review it")
			} else {
				m.Report(n, err.Error())
			}
		}
	}
}

// Load finds and runs a script. It fails if the script is already loaded.
func (m *Manager) Load(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.loadLocked(name)
}

func (m *Manager) loadLocked(name string) error {
	if _, ok := m.loaded[name]; ok {
		return fmt.Errorf("%s is already loaded", name)
	}
	src, err := find(m.Root, name)
	if err != nil {
		return err
	}
	if m.needsApproval(src.header) {
		return &ApprovalError{Header: src.header}
	}
	if err := m.checkDependencies(src.header); err != nil {
		return err
	}
	s := newScript(src, m)
	if err := s.run(); err != nil {
		return err
	}
	m.loaded[name] = s
	m.order = append(m.order, name)
	m.publish()
	if m.starting {
		m.pendingReady = append(m.pendingReady, name)
	} else {
		m.queueReady(name)
	}
	return nil
}

// Unload stops a script and drops its handlers and timers.
func (m *Manager) Unload(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.unloadLocked(name)
}

func (m *Manager) unloadLocked(name string) error {
	s, ok := m.loaded[name]
	if !ok {
		return fmt.Errorf("%s is not loaded", name)
	}
	s.Close()
	delete(m.loaded, name)
	defer m.publish()
	for i, n := range m.order {
		if n == name {
			m.order = append(m.order[:i], m.order[i+1:]...)
			break
		}
	}
	return nil
}

// Reload unloads name (if loaded) and loads it again.
func (m *Manager) Reload(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.loaded[name]; ok {
		m.unloadLocked(name)
	}
	return m.loadLocked(name)
}

// ReloadAll reloads every loaded script, in load order.
func (m *Manager) ReloadAll() []error {
	m.mu.Lock()
	names := append([]string(nil), m.order...)
	m.mu.Unlock()
	var errs []error
	for _, n := range names {
		if err := m.Reload(n); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", n, err))
		}
	}
	return errs
}

// Enable moves name into the autoload folder, so it loads at every start, and
// loads it now.
func (m *Manager) Enable(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	src, err := find(m.Root, name)
	if err != nil {
		return err
	}
	if m.needsApproval(src.header) {
		return &ApprovalError{Header: src.header}
	}
	if err := m.moveLocked(src, true); err != nil {
		return err
	}
	if _, ok := m.loaded[name]; ok {
		return nil
	}
	return m.loadLocked(name)
}

// Disable moves name out of the autoload folder and unloads it.
func (m *Manager) Disable(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	src, ferr := find(m.Root, name)
	_, isLoaded := m.loaded[name]
	if ferr != nil && !isLoaded {
		return ferr
	}
	if ferr == nil && src.autoload {
		if err := m.moveLocked(src, false); err != nil {
			return err
		}
	} else if !isLoaded {
		return errors.New(name + " is not in the autoload folder or loaded")
	}
	if isLoaded {
		m.unloadLocked(name)
	}
	return nil
}

// Autoload moves name into the autoload folder without loading it.
func (m *Manager) Autoload(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	src, err := find(m.Root, name)
	if err != nil {
		return err
	}
	if !src.autoload && m.needsApproval(src.header) {
		return &ApprovalError{Header: src.header}
	}
	return m.moveLocked(src, true)
}

// Unautoload moves name back out of the autoload folder. A loaded script keeps
// running until it is unloaded.
func (m *Manager) Unautoload(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	src, err := find(m.Root, name)
	if err != nil {
		return err
	}
	return m.moveLocked(src, false)
}

// moveLocked puts the script into (in=true) or out of the autoload folder. It
// never overwrites anything.
func (m *Manager) moveLocked(src source, in bool) error {
	if src.autoload == in {
		return nil
	}
	from, to := m.Root, filepath.Join(m.Root, AutoloadDir)
	if !in {
		from, to = to, from
	}
	name := src.header.Name
	if src.dir == "" {
		name += ".lua"
	}
	if err := os.MkdirAll(to, 0o700); err != nil {
		return err
	}
	dst := filepath.Join(to, name)
	if _, err := os.Lstat(dst); err == nil {
		return fmt.Errorf("%s already exists", dst)
	}
	return os.Rename(filepath.Join(from, name), dst)
}

// Info describes a script for /script list.
type Info struct {
	Name        string
	Version     string
	Description string
	Permissions []string
	Loaded      bool
	Enabled     bool
	NeedsOK     bool // asks for something the user has not approved
	Failed      bool // stopped after repeated errors
	Err         string
	Source      string // "Local" or "Online"
	Latest      string // published version when it differs from the installed one
	Remote      bool   // published but not installed
}

// List returns every script on disk plus any loaded script whose file vanished.
func (m *Manager) List() []Info {
	m.mu.Lock()
	defer m.mu.Unlock()
	seen := map[string]bool{}
	m.omu.Lock()
	online := m.online
	m.omu.Unlock()
	var out []Info
	for _, n := range Available(m.Root) {
		seen[n] = true
		inf := Info{Name: n, Enabled: false}
		if src, err := find(m.Root, n); err != nil {
			inf.Err = err.Error()
		} else {
			inf.Version, inf.Description, inf.Permissions = src.header.Version, src.header.Description, src.header.Permissions
			inf.Enabled = src.autoload
			inf.NeedsOK = m.needsApproval(src.header)
		}
		inf.Source = "Local"
		for _, e := range online {
			if e.Name == n && e.Version != inf.Version {
				inf.Latest = e.Version
			}
		}
		if s, ok := m.loaded[n]; ok {
			inf.Loaded, inf.Failed = true, s.Disabled()
			if inf.Err == "" {
				inf.Err = failedErr(s)
			}
		}
		out = append(out, inf)
	}
	for n, s := range m.loaded {
		if !seen[n] {
			out = append(out, Info{Name: n, Loaded: true, Failed: s.Disabled(), Err: failedErr(s),
				Permissions: s.Header.Permissions, Source: "Local"})
		}
	}
	for _, e := range online {
		if !seen[e.Name] && m.loaded[e.Name] == nil {
			out = append(out, Info{Name: e.Name, Version: e.Version, Description: e.Description,
				Permissions: e.Permissions, Source: "Online", Remote: true})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// publish makes the current load order visible to dispatch. Called with m.mu held.
func (m *Manager) publish() {
	out := make([]*Script, 0, len(m.order))
	for _, n := range m.order {
		out = append(out, m.loaded[n])
	}
	m.cur.Store(&out)
}

// snapshot is the loaded scripts in load order. It takes no lock, so dispatch
// never waits for a load that is running a script's top level.
func (m *Manager) snapshot() []*Script {
	if p := m.cur.Load(); p != nil {
		return *p
	}
	return nil
}

// Scripts returns the loaded scripts in load order.
func (m *Manager) Scripts() []*Script { return m.snapshot() }

func (m *Manager) dataDir(name string) string { return filepath.Join(m.Root, "data", name) }
func (m *Manager) logDir(name string) string  { return filepath.Join(m.Root, "logs", name) }

// Close unloads everything.
func (m *Manager) Close() {
	m.closeOnce.Do(func() { close(m.done); m.notify(emitJob{event: "shutdown"}) })
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, n := range append([]string(nil), m.order...) {
		m.unloadLocked(n)
	}
}

// failedErr is the error to show for a script that stopped itself.
func failedErr(s *Script) string {
	if s.Disabled() {
		return s.LastError()
	}
	return ""
}
