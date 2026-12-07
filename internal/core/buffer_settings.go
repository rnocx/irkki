package core

import (
	"time"
)

// BufferSettingsFor returns the saved buffer layout and read state for a
// profile (networkID empty) or for one soju/ZNC child of that profile.
func (p Profile) BufferSettingsFor(networkID string) BufferSettings {
	if networkID == "" {
		return BufferSettings{Order: p.BufferOrder, Closed: p.ClosedBuffers, Read: p.ReadMarkers, Hidden: p.HiddenBuffers, Muted: p.MutedBuffers, Quiet: p.QuietBuffers}
	}
	return p.NetworkSettings[networkID]
}

// SetBufferSettings stores layout and read state. Read markers only advance:
// a timestamp already saved that is newer than the supplied one is kept, so a
// frontend with an older view cannot move the shared read position backwards.
func (p *Profile) SetBufferSettings(networkID string, s BufferSettings) {
	read := map[string]time.Time{}
	for key, at := range p.BufferSettingsFor(networkID).Read {
		read[key] = at
	}
	for key, at := range s.Read {
		if at.After(read[key]) {
			read[key] = at
		}
	}
	s.Read = read
	if networkID == "" {
		p.BufferOrder, p.ClosedBuffers, p.ReadMarkers, p.HiddenBuffers = s.Order, s.Closed, s.Read, s.Hidden
		p.MutedBuffers, p.QuietBuffers = s.Muted, s.Quiet
		return
	}
	if p.NetworkSettings == nil {
		p.NetworkSettings = map[string]BufferSettings{}
	}
	p.NetworkSettings[networkID] = s
}

// Update applies fn to one saved profile under the cross-process lock and
// writes the result. Unlike Merge it does not reject concurrent edits, so it
// suits frequent last-writer settings such as read markers and buffer order.
// A profile that is not saved yet is silently skipped.
func (r Repository) Update(id string, fn func(*Profile)) error {
	unlock, err := lockSettings(r.Path)
	if err != nil {
		return err
	}
	defer unlock()
	profiles, err := r.Load()
	if err != nil {
		if MissingProfiles(err) {
			return nil
		}
		return err
	}
	for i := range profiles {
		if profiles[i].ID == id {
			fn(&profiles[i])
			return saveProfilesAt(r.Path, profiles)
		}
	}
	return nil
}

// LoadBufferSettings reads the saved settings of a profile or child network.
func (r Repository) LoadBufferSettings(profileID, networkID string) (BufferSettings, bool) {
	profiles, err := r.Load()
	if err != nil {
		return BufferSettings{}, false
	}
	for _, p := range profiles {
		if p.ID == profileID {
			return p.BufferSettingsFor(networkID), true
		}
	}
	return BufferSettings{}, false
}

// SaveBufferSettings stores settings for a profile or child network.
func (r Repository) SaveBufferSettings(profileID, networkID string, s BufferSettings) error {
	return r.Update(profileID, func(p *Profile) { p.SetBufferSettings(networkID, s) })
}
