package ui

import (
	"encoding/json"
	"fmt"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"github.com/rnocx/irkki/internal/core"
	"strings"
)

// NewShared opens the production desktop with the same repository as irkki.
// New remains suitable for embedding with an application's own Fyne preferences.
func NewShared(a fyne.App) fyne.Window {
	s := newWorkspace(a)
	s.startScripts()
	repo, err := core.DefaultRepository()
	if err == nil {
		s.profileRepository = &repo
		err = s.networks[0].view.reloadProfiles()
	}
	if err != nil {
		dialog.ShowError(err, s.w)
	}
	return s.w
}
func (v *view) reloadProfiles() error {
	repo := v.workspace.profileRepository
	profiles, err := repo.Load()
	if err != nil && !core.MissingProfiles(err) {
		return err
	}
	if !v.app.Preferences().Bool("sharedConnectionsMigrated") {
		var legacy []core.Profile
		raw := v.app.Preferences().String("connections")
		if strings.TrimSpace(raw) != "" {
			if e := json.Unmarshal([]byte(raw), &legacy); e != nil {
				return fmt.Errorf("cannot migrate older connection settings: %w", e)
			}
		}
		current := core.CloneProfiles(profiles)
		ids, names := map[string]bool{}, map[string]bool{}
		for _, p := range current {
			ids[p.ID] = true
			names[p.Name] = true
		}
		for _, p := range legacy {
			if ids[p.ID] {
				continue
			}
			base := p.Name
			for suffix := 1; names[p.Name]; suffix++ {
				p.Name = fmt.Sprintf("%s (desktop %d)", base, suffix)
			}
			ids[p.ID] = true
			names[p.Name] = true
			current = append(current, p)
		}
		profiles, err = repo.Merge(profiles, current)
		if err != nil {
			return err
		}
		v.app.Preferences().SetBool("sharedConnectionsMigrated", true)
	} else if core.MissingProfiles(err) {
		profiles, err = repo.Merge(nil, nil)
		if err != nil {
			return err
		}
	}
	v.profiles = profiles
	v.profileBase = core.CloneProfiles(profiles)
	return nil
}
