package core

import (
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/BurntSushi/toml"
)

// ProfileState is what Irkki remembers about a connection as you use it: the
// order of your buffers, which are closed, hidden, muted or quiet, and how far
// you have read. None of it is configuration, so it lives in state.toml beside
// config.toml and stays out of the file people edit by hand.
type ProfileState struct {
	NetworkSettings map[string]BufferSettings `toml:"network_settings,omitempty"`
	BufferOrder     []string                  `toml:"buffer_order,omitempty"`
	ClosedBuffers   map[string]bool           `toml:"closed_buffers,omitempty"`
	HiddenBuffers   map[string]bool           `toml:"hidden_buffers,omitempty"`
	MutedBuffers    map[string]bool           `toml:"muted_buffers,omitempty"`
	QuietBuffers    map[string]bool           `toml:"quiet_buffers,omitempty"`
	ReadMarkers     map[string]time.Time      `toml:"read_markers,omitempty"`
}

type stateFile struct {
	Profiles map[string]ProfileState `toml:"profiles"`
}

func statePathFor(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), "state.toml")
}

func (s ProfileState) empty() bool {
	return len(s.NetworkSettings) == 0 && len(s.BufferOrder) == 0 && len(s.ClosedBuffers) == 0 && len(s.HiddenBuffers) == 0 && len(s.MutedBuffers) == 0 && len(s.QuietBuffers) == 0 && len(s.ReadMarkers) == 0
}

// mergeState fills each profile's remembered state from state.toml. A profile
// the file does not mention keeps whatever config.toml still holds, which is
// how files written by older versions carry over.
func mergeState(cfg *Config, configPath string) {
	data, err := os.ReadFile(statePathFor(configPath))
	if err != nil {
		return
	}
	var f stateFile
	if _, err := toml.Decode(string(data), &f); err != nil {
		return
	}
	for i := range cfg.Profiles {
		s, ok := f.Profiles[cfg.Profiles[i].ID]
		if !ok {
			continue
		}
		p := &cfg.Profiles[i]
		p.NetworkSettings, p.BufferOrder, p.ClosedBuffers = s.NetworkSettings, s.BufferOrder, s.ClosedBuffers
		p.HiddenBuffers, p.MutedBuffers, p.QuietBuffers, p.ReadMarkers = s.HiddenBuffers, s.MutedBuffers, s.QuietBuffers, s.ReadMarkers
	}
}

// splitState takes the remembered state out of the profiles, leaving only
// settings, and returns it for state.toml.
func splitState(cfg Config) (Config, stateFile) {
	out := stateFile{Profiles: map[string]ProfileState{}}
	profiles := make([]Profile, len(cfg.Profiles))
	copy(profiles, cfg.Profiles)
	for i := range profiles {
		p := &profiles[i]
		s := ProfileState{p.NetworkSettings, p.BufferOrder, p.ClosedBuffers, p.HiddenBuffers, p.MutedBuffers, p.QuietBuffers, p.ReadMarkers}
		if !s.empty() && p.ID != "" {
			out.Profiles[p.ID] = s
		}
		p.NetworkSettings, p.BufferOrder, p.ClosedBuffers = nil, nil, nil
		p.HiddenBuffers, p.MutedBuffers, p.QuietBuffers, p.ReadMarkers = nil, nil, nil, nil
	}
	cfg.Profiles = profiles
	return cfg, out
}

func saveStateAt(configPath string, f stateFile) error {
	path := statePathFor(configPath)
	if len(f.Profiles) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".state-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err = tmp.Chmod(0600); err == nil {
		_, _ = tmp.WriteString("# Irkki remembers this as you use it: buffer order, closed, hidden and muted\n# buffers, and read positions. It is not configuration. See config.toml for that.\n\n")
		err = toml.NewEncoder(tmp).Encode(f)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
