package core

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// PlaybackMark is the newest server time seen on a network whose missed lines
// are replayed on request (ZNC's playback module), so the next request can
// start there.
type PlaybackMark struct {
	// Source identifies the server and login the mark was taken from. A mark
	// means nothing for another one.
	Source string    `json:"source"`
	Since  time.Time `json:"since"`
}

// The marks have their own file beside config.toml. They change with nearly
// every line, and must not take part in the merging of edited connections.
func playbackPathFor(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), "playback.json")
}

func readPlayback(path string) (map[string]PlaybackMark, error) {
	marks := map[string]PlaybackMark{}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return marks, nil
	}
	if err != nil {
		return nil, err
	}
	if json.Unmarshal(data, &marks) != nil || marks == nil {
		marks = map[string]PlaybackMark{} // unreadable: ask for everything again
	}
	return marks, nil
}

// LoadPlaybackMark returns the saved time for one network, or the zero time
// when nothing is known about it.
func (r Repository) LoadPlaybackMark(profileID, networkID, source string) time.Time {
	marks, err := readPlayback(playbackPathFor(r.Path))
	if m := marks[profileID+"/"+networkID]; err == nil && m.Source == source {
		return m.Since
	}
	return time.Time{}
}

// SavePlaybackMark records the time for one network. It only moves forward,
// unless the server or login changed.
func (r Repository) SavePlaybackMark(profileID, networkID string, mark PlaybackMark) error {
	unlock, err := lockSettings(r.Path)
	if err != nil {
		return err
	}
	defer unlock()
	path := playbackPathFor(r.Path)
	marks, err := readPlayback(path)
	if err != nil {
		return err
	}
	key := profileID + "/" + networkID
	if old := marks[key]; old.Source == mark.Source && !mark.Since.After(old.Since) {
		return nil
	}
	marks[key] = mark
	data, err := json.Marshal(marks)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".playback-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(data); err == nil {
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
