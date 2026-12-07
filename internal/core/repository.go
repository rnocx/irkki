package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/gofrs/flock"
)

// Repository is shared by both frontends. A cross-process lock and three-way
// field merge preserve unrelated edits; conflicting edits are reported.
type Repository struct{ Path string }

func DefaultRepository() (Repository, error) { p, e := ProfilesPath(); return Repository{p}, e }
func (r Repository) Load() ([]Profile, error) {
	data, e := os.ReadFile(r.Path)
	if e != nil {
		if filepath.Ext(r.Path) == ".toml" && errors.Is(e, os.ErrNotExist) {
			if legacy, legacyErr := LegacyProfilesPath(); legacyErr == nil && legacy != r.Path {
				return loadJSONProfiles(legacy)
			}
		}
		return nil, e
	}
	if filepath.Ext(r.Path) == ".toml" {
		var cfg Config
		_, e = toml.Decode(string(data), &cfg)
		mergeState(&cfg, r.Path)
		return cfg.Profiles, e
	}
	var p []Profile
	e = json.Unmarshal(data, &p)
	return p, e
}
func CloneProfiles(p []Profile) []Profile {
	data, _ := json.Marshal(p)
	var out []Profile
	json.Unmarshal(data, &out)
	return out
}
func (r Repository) Merge(base, current []Profile) ([]Profile, error) {
	unlock, e := lockSettings(r.Path)
	if e != nil {
		return nil, e
	}
	defer unlock()
	disk, e := r.Load()
	if e != nil && !MissingProfiles(e) {
		return nil, e
	}
	merged, e := MergeProfiles(base, current, disk)
	if e != nil {
		return nil, e
	}
	if e = saveProfilesAt(r.Path, merged); e != nil {
		return nil, e
	}
	return merged, nil
}
func MergeProfiles(base, current, disk []Profile) ([]Profile, error) {
	old, now := map[string]Profile{}, map[string]Profile{}
	for _, p := range base {
		old[p.ID] = p
	}
	for _, p := range current {
		now[p.ID] = p
	}
	result := CloneProfiles(disk)
	for id, p := range old {
		if _, ok := now[id]; ok {
			continue
		}
		for i, d := range result {
			if d.ID == id {
				a, _ := json.Marshal(p)
				b, _ := json.Marshal(d)
				if !bytes.Equal(a, b) {
					return nil, fmt.Errorf("connection %q changed elsewhere; reload before deleting", p.Name)
				}
				result = append(result[:i], result[i+1:]...)
				break
			}
		}
	}
	for _, p := range current {
		b, existed := old[p.ID]
		index := -1
		for i, d := range result {
			if d.ID == p.ID {
				index = i
				break
			}
		}
		if index < 0 {
			if existed {
				oldData, _ := json.Marshal(b)
				newData, _ := json.Marshal(p)
				if bytes.Equal(oldData, newData) {
					continue
				}
				return nil, fmt.Errorf("connection %q was deleted elsewhere; reload", p.Name)
			}
			result = append(result, p)
			continue
		}
		maps := func(p Profile) map[string]json.RawMessage {
			data, _ := json.Marshal(p)
			var m map[string]json.RawMessage
			json.Unmarshal(data, &m)
			return m
		}
		bm, cm, dm := maps(b), maps(p), maps(result[index])
		if !existed {
			a, _ := json.Marshal(p)
			b, _ := json.Marshal(result[index])
			if !bytes.Equal(a, b) {
				return nil, fmt.Errorf("connection %q was added elsewhere; reload settings", p.Name)
			}
			bm = cm
		} // An independently added profile may only be reused unchanged.
		keys := map[string]bool{}
		for key := range bm {
			keys[key] = true
		}
		for key := range cm {
			keys[key] = true
		}
		for key := range keys {
			value := cm[key]
			if bytes.Equal(value, bm[key]) {
				continue
			}
			if !bytes.Equal(dm[key], bm[key]) && !bytes.Equal(dm[key], value) {
				return nil, fmt.Errorf("connection %q: %s changed elsewhere; reload settings", p.Name, key)
			}
			if value == nil {
				delete(dm, key)
			} else {
				dm[key] = value
			}
		}
		data, _ := json.Marshal(dm)
		var merged Profile
		if err := json.Unmarshal(data, &merged); err != nil {
			return nil, err
		}
		result[index] = merged
	}
	return result, nil
}

// All configuration read/modify/write operations must hold this same lock.
// The lower-level saveConfigAt and saveProfilesAt helpers assume it is held.
func lockSettings(path string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	lock := flock.New(path + ".lock")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	ok, err := lock.TryLockContext(ctx, 10*time.Millisecond)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("connection settings are busy; try again")
	}
	return func() { _ = lock.Unlock() }, nil
}
