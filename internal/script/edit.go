package script

import (
	"context"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"
)

// ApplyEdit checks an installed script before replacing it. On initialization
// failure restore the previous file and restart it if it was running.
func (m *Manager) ApplyEdit(old Source, text string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if old.Online || old.Truncated || !ValidName(old.Name) || len(text) > maxScriptSize || !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return fmt.Errorf("expected a complete local UTF-8 script of at most %d bytes", maxScriptSize)
	}
	src, err := find(m.Root, old.Name)
	if err != nil {
		return err
	}
	disk, err := os.ReadFile(src.entry)
	if err != nil {
		return err
	}
	if old.Path != src.entry || old.Text != string(disk) {
		return fmt.Errorf("file changed on disk, reopen it before applying")
	}
	h := src.header
	if src.dir == "" {
		h, err = parseBlock([]byte(text))
		if err != nil {
			return err
		}
		if h.Name == "" {
			h.Name = old.Name
		}
		if h.Name != old.Name {
			return fmt.Errorf("keep the script name %q", old.Name)
		}
		if err = h.Validate(); err != nil {
			return err
		}
	}
	L := newState()
	defer L.Close()
	if _, err = L.Load(strings.NewReader(text), old.Name+".lua"); err != nil {
		return err
	}
	if err = m.checkDependencies(h); err != nil {
		return err
	}
	if m.needsApproval(h) {
		return &ApprovalError{Header: h}
	}
	if err = writeAtomic(src.entry, []byte(text)); err != nil {
		return err
	}
	running := m.loaded[old.Name] != nil
	if running {
		m.unloadLocked(old.Name)
	}
	if err = m.loadLocked(old.Name); err == nil {
		return nil
	}
	if restore := writeAtomic(src.entry, disk); restore != nil {
		return fmt.Errorf("%w (restore failed: %v)", err, restore)
	}
	if running {
		if restart := m.loadLocked(old.Name); restart != nil {
			return fmt.Errorf("%w (restart failed: %v)", err, restart)
		}
	}
	return fmt.Errorf("previous file restored: %w", err)
}

func (m *Manager) checkDependencies(h Header) error {
	for _, name := range h.Dependencies {
		if _, err := find(m.Root, name); err != nil {
			return fmt.Errorf("%s requires %s: %w", h.Name, name, err)
		}
	}
	return nil
}

// InstallPlan lists missing dependencies first, using the index displayed
// in Browse. Installation uses the same checksums that were reviewed.
func (m *Manager) InstallPlan(name string) ([]CatalogEntry, error) {
	m.omu.Lock()
	catalog := m.online
	m.omu.Unlock()
	var plan []CatalogEntry
	visited := map[string]bool{}
	var visit func(string) error
	visit = func(n string) error {
		if !ValidName(n) {
			return fmt.Errorf("invalid dependency %q", n)
		}
		if done, ok := visited[n]; ok {
			if !done {
				return fmt.Errorf("cyclic dependency at %s", n)
			}
			return nil
		}
		if n != name {
			if _, err := find(m.Root, n); err == nil {
				return nil
			}
		}
		e := pick(catalog, n)
		if e == nil {
			return fmt.Errorf("%s missing from catalog", n)
		}
		visited[n] = false
		for _, d := range e.Dependencies {
			if err := visit(d); err != nil {
				return err
			}
		}
		visited[n] = true
		plan = append(plan, *e)
		return nil
	}
	err := visit(name)
	return plan, err
}

// InstallReviewed stops on the first failure. Only the final entry may
// replace an existing file.
func (m *Manager) InstallReviewed(ctx context.Context, plan []CatalogEntry, update bool) (string, error) {
	var note string
	for i, e := range plan {
		if !ValidName(e.Name) || e.Path != "scripts/"+e.Name+".lua" {
			return "", fmt.Errorf("invalid catalog entry")
		}
		var err error
		note, err = m.installFrom(ctx, e.Name, update && i == len(plan)-1, plan)
		if err != nil {
			return "", err
		}
	}
	return note, nil
}
