//go:build cgo && !ci

package gioui

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/session"
)

// The terminal client, /server, a relay guest and a text editor all change the
// same config.toml, so saved profiles are followed while Irkki runs.

// A profile has to be missing this long before its network goes, so two reads
// of a half-written file close together don't remove it.
var absentFor = configPoll

// reloaded tells someone whose typing was replaced why.
const reloaded = "This connection changed outside this window, so it was reloaded."

var (
	errProfileGone    = errors.New("this connection was removed outside this window")
	errProfileChanged = errors.New("this connection changed outside this window")
)

// take makes src the running settings. A password belongs to the server and
// account it was typed for, and is forgotten when either differs.
func (n *network) take(src core.Profile) {
	account, ssh := core.CredentialKey(n.Profile, false), core.CredentialKey(n.Profile, true)
	replaced := src.Password != n.Profile.Password
	secret := n.Profile.SSHSecret
	copyEdited(&n.Profile, src)
	n.Profile.Password = src.Password
	if replaced || core.CredentialKey(n.Profile, false) != account {
		n.Secret = ""
	}
	if n.Profile.SSHSecret == "" && core.CredentialKey(n.Profile, true) == ssh {
		n.Profile.SSHSecret = secret
	}
}

// differs reports whether the settings edited in Connections differ.
func differs(have, saved core.Profile) bool {
	next := have
	copyEdited(&next, saved)
	next.Password, next.SSHSecret = saved.Password, have.SSHSecret
	if slices.Equal(have.Channels, saved.Channels) { // nil and empty are alike
		next.Channels = have.Channels
	}
	return !reflect.DeepEqual(have, next)
}

// syncProfiles brings the networks up to date with config.toml. The read waits
// for the writes already queued. Caller holds a.mgr.
func (a *App) syncProfiles() {
	if a.demo || !a.mgr.Persist {
		return
	}
	a.saves.add(func() {
		// A file that is missing or empty is usually one being rewritten, and
		// reading it would fall back to the old connections.json.
		path, err := core.ConfigPath()
		if err != nil {
			return
		}
		if info, err := os.Stat(path); err != nil || info.Size() == 0 {
			return
		}
		profiles, err := core.LoadProfiles()
		if err != nil {
			return // nothing is removed on the strength of a file that can't be read
		}
		a.update(func() { a.applyProfiles(profiles) })
	})
}

func (a *App) applyProfiles(profiles []core.Profile) {
	disk := map[string]core.Profile{}
	for _, p := range profiles {
		// A relay is not a profile, whatever a file says.
		if p.ID != "" && p.ParentID == "" && p.Backend != "irkki" {
			disk[p.ID] = p
		}
	}
	c := &a.connect
	for _, n := range a.profileNetworks() {
		if n.Parent != nil || n.ID == "" || a.saving[n.ID] > 0 {
			continue
		}
		live := n.Phase() != session.PhaseOffline || n.RetryPaused()
		p, found := disk[n.ID]
		if !found {
			switch {
			case !a.onDisk[n.ID]: // not written yet
			case a.absent[n.ID].IsZero():
				a.absent[n.ID] = time.Now()
			case time.Since(a.absent[n.ID]) < absentFor:
			case live:
				n.gone = true
			default:
				delete(a.onDisk, n.ID)
				shown := c.loaded == n.ID
				if shown {
					c.loaded, c.sel = "", ""
				}
				a.mgr.Remove(n.Network)
				if shown && c.open {
					a.selectFirst()
				}
			}
			continue
		}
		n.gone = false
		delete(a.absent, n.ID)
		if !differs(n.edited(), p) {
			continue
		}
		if live {
			next := n.edited()
			copyEdited(&next, p)
			next.Password = p.Password
			n.saved = &next
		} else {
			n.take(p)
			n.saved = nil
		}
		delete(a.saveFailed, n.ID)
		delete(a.unwritten, n.ID)
		if c.loaded == n.ID {
			typed := c.form.signature() != c.clean
			a.loadForm(n.edited())
			if typed {
				c.saveErr = reloaded
			}
		}
	}
	for _, p := range profiles {
		// A relay is never a profile, whatever a hand edit says.
		if p.ID == "" || p.ParentID != "" || p.Backend == "irkki" {
			continue
		}
		if a.mgr.Network(p.ID) == nil && a.saving[p.ID] == 0 {
			a.netOf(a.mgr.Add(p)).Notice("Server", "Not connected. Press Ctrl+N to connect.")
		}
		a.onDisk[p.ID] = true
	}
}

// loadForm fills the Connections form and remembers what it was filled from,
// which is what a save is measured against.
func (a *App) loadForm(p core.Profile) {
	c := &a.connect
	c.base = p
	c.form.load(p)
	c.form.pass.SetText("")
	c.sig = c.form.signature()
	c.clean = c.sig
	c.dirty, c.errList, c.errs = false, nil, nil
	delete(a.saveFailed, p.ID)
}

// writeProfile puts an edit into the configuration. old is what the edit was
// made from, and known says the profile has been in the file. An edit of one
// that was removed, moved or given another login meanwhile is refused, and
// other fields changed elsewhere are left as they are.
func writeProfile(cfg *core.Config, old, p core.Profile, known bool) error {
	var base []core.Profile
	i := slices.IndexFunc(cfg.Profiles, func(q core.Profile) bool { return q.ID == p.ID })
	switch {
	case i < 0 && known:
		return errProfileGone
	case i >= 0 && old.ID != "":
		now := cfg.Profiles[i]
		if core.CredentialKey(now, false) != core.CredentialKey(old, false) ||
			core.CredentialKey(now, true) != core.CredentialKey(old, true) || now.PublicOnly != old.PublicOnly {
			return errProfileChanged
		}
		base = []core.Profile{old}
	}
	merged, err := core.MergeProfiles(base, []core.Profile{p}, cfg.Profiles)
	if err != nil {
		return fmt.Errorf("%w: %v", errProfileChanged, err)
	}
	cfg.Profiles = merged
	return nil
}

// stillSaved reports whether a connection is still the one a password was read
// for. It can be changed or removed while that waits.
func (a *App) stillSaved(n *network, p core.Profile) bool {
	return a.mgr.Network(p.ID) == n.Network && core.CredentialKey(n.edited(), false) == core.CredentialKey(p, false)
}

// guestWarning says where a password goes when a relay guest chose the address.
func guestWarning(p core.Profile) string {
	if !p.PublicOnly {
		return ""
	}
	return " A relay guest chose this address. What you type is sent to " + core.ShortAddress(p.Address, 60) + "."
}
