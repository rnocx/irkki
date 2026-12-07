package script

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Approval records what the user agreed to for one script. It covers a header
// only if every permission and every host the header asks for is listed.
type Approval struct {
	Permissions []string  `json:"permissions"`
	Hosts       []string  `json:"hosts,omitempty"`
	Version     string    `json:"version,omitempty"`
	At          time.Time `json:"at"`
}

func (a Approval) covers(h Header) bool {
	for _, p := range h.Permissions {
		if !slices.Contains(a.Permissions, p) {
			return false
		}
	}
	for _, host := range h.Hosts {
		if !slices.Contains(a.Hosts, host) {
			return false
		}
	}
	return true
}

// ApprovalError is returned when a script asks for something the user has not
// approved. The frontend shows Header to the user and calls Approve.
type ApprovalError struct{ Header Header }

func (e *ApprovalError) Error() string {
	return fmt.Sprintf("%s needs approval for %s", e.Header.Name, e.Header.Describe())
}

// Describe lists what a header asks for, for prompts and messages.
func (h Header) Describe() string {
	var parts []string
	for _, p := range h.Permissions {
		switch p {
		case PermNet:
			parts = append(parts, "net ("+strings.Join(h.Hosts, ", ")+")")
		default:
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, ", ")
}

func (m *Manager) approvalsPath() string { return filepath.Join(m.Root, "approvals.json") }

func (m *Manager) readApprovals() {
	b, err := os.ReadFile(m.approvalsPath())
	if err != nil {
		return
	}
	var f struct {
		Approved map[string]Approval `json:"approved"`
	}
	if json.Unmarshal(b, &f) == nil && f.Approved != nil {
		m.approvals = f.Approved
	}
}

func (m *Manager) writeApprovals() error {
	b, err := json.MarshalIndent(struct {
		Approved map[string]Approval `json:"approved"`
	}{m.approvals}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(m.Root, 0o700); err != nil {
		return err
	}
	tmp := m.approvalsPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, m.approvalsPath())
}

// needsApproval reports whether h asks for anything not yet approved. A script
// that asks for no permission needs none.
func (m *Manager) needsApproval(h Header) bool {
	if len(h.Permissions) == 0 {
		return false
	}
	ap, ok := m.approvals[h.Name]
	return !ok || !ap.covers(h)
}

// Approve saves the user's consent for exactly the header they were shown. If
// the file changed since, the next load asks again.
func (m *Manager) Approve(h Header) error {
	if err := h.Validate(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, err := find(m.Root, h.Name); err != nil {
		return err
	}
	m.approvals[h.Name] = Approval{
		Permissions: slices.Clone(h.Permissions), Hosts: slices.Clone(h.Hosts),
		Version: h.Version, At: time.Now().UTC(),
	}
	return m.writeApprovals()
}

// Revoke forgets the approval for name and unloads the script if it is loaded.
func (m *Manager) Revoke(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.approvals[name]; !ok {
		return fmt.Errorf("%s has no saved approval", name)
	}
	delete(m.approvals, name)
	if _, ok := m.loaded[name]; ok {
		m.unloadLocked(name)
	}
	return m.writeApprovals()
}
