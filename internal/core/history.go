package core

import (
	"sync"
	"time"

	"github.com/rnocx/irkki/internal/history"
	"github.com/rnocx/irkki/internal/irc"
)

// HistorySettings is the [history] table. A missing table or a missing
// "enabled" key means history is on.
type HistorySettings struct {
	Enabled *bool `toml:"enabled,omitempty"`
}

// HistoryEnabled reports whether the on-disk log is switched on.
func (c Config) HistoryEnabled() bool {
	return c.History == nil || c.History.Enabled == nil || *c.History.Enabled
}

var (
	historyOnce  sync.Once
	historyStore *history.Store
)

// History returns the process-wide log, opening it on first use. It returns nil
// when the user turned history off or the file can't be opened, and a nil store
// ignores every call.
func History() *history.Store {
	historyOnce.Do(func() {
		cfg, err := LoadConfig()
		if err == nil && !cfg.HistoryEnabled() {
			return
		}
		path, err := history.DefaultPath()
		if err != nil {
			return
		}
		if s, err := history.Open(path); err == nil {
			historyStore = s
		}
	})
	return historyStore
}

// CloseHistory flushes and closes the log. Call it once on exit.
func CloseHistory() {
	if historyStore != nil {
		_ = historyStore.Close()
	}
}

// LogLine records one chat line for a profile. Pass the profile's own roster so
// buffer names fold the way that server folds them.
func LogLine(profile string, roster *irc.Roster, buffer, msgID string, at time.Time, author, text string, kind EventKind, highlight, action bool) {
	if buffer == "" || buffer == "Server" || profile == "" || kind != EventNone {
		return
	}
	key := buffer
	if roster != nil {
		key = roster.Fold(buffer)
	}
	History().Add(history.Record{
		Profile: profile, Buffer: buffer, Key: key, MsgID: msgID, At: at,
		Author: author, Text: text, Highlight: highlight, Action: action,
	})
}

// SetHistoryEnabled writes [history] enabled to config.toml. The log is opened
// once per run, so a change takes effect the next time Irkki starts.
func SetHistoryEnabled(on bool) error {
	return UpdateConfig(func(cfg *Config) error {
		if on && (cfg.History == nil || cfg.History.Enabled == nil) {
			return nil // already the default, so keep the file free of a [history] table
		}
		cfg.History = &HistorySettings{Enabled: &on}
		return nil
	})
}
