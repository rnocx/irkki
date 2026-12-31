//go:build cgo && !ci

package gioui

import (
	"crypto/sha256"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/openurl"
)

// configPoll is how often config.toml is checked for a hand edit.
const configPoll = 3 * time.Second

// configWatch remembers the content of config.toml that is already in effect,
// either because it was read at start, applied after an edit, or written by
// this process. A change is only acted on when the content differs.
type configWatch struct {
	mu   sync.Mutex
	seen [sha256.Size]byte
	have bool
}

func fileDigest(path string) ([sha256.Size]byte, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return [sha256.Size]byte{}, false
	}
	return sha256.Sum256(data), true
}

// mark records the file as already handled.
func (w *configWatch) mark(path string) {
	d, ok := fileDigest(path)
	w.mu.Lock()
	w.seen, w.have = d, ok
	w.mu.Unlock()
}

// changed reports whether the file differs from what was last handled, and
// records it as handled.
func (w *configWatch) changed(path string) bool {
	d, ok := fileDigest(path)
	w.mu.Lock()
	defer w.mu.Unlock()
	if ok == w.have && d == w.seen {
		return false
	}
	w.seen, w.have = d, ok
	return ok
}

// startConfigWatch applies hand edits of config.toml while the client runs.
// Writes made by this process (every save goes through core's writer) are
// recognised by their content and never applied again.
func (a *App) startConfigWatch() {
	path, err := core.ConfigPath()
	if err != nil {
		return
	}
	a.cfgWatch.mark(path)
	core.OnConfigWrite(func(p string) {
		if p == path {
			a.cfgWatch.mark(p)
		}
	})
	go func() {
		for range time.Tick(configPoll) {
			a.checkConfig(path)
			// Followed on their own: a save made here can hide an outside edit
			// from the file check above.
			a.update(a.syncProfiles)
		}
	}()
}

// checkConfig applies config.toml if it was edited since it was last handled.
// It reports whether it applied anything. Call it without the manager lock.
func (a *App) checkConfig(path string) bool {
	if !a.cfgWatch.changed(path) {
		return false
	}
	cfg, err := core.LoadConfig()
	if err != nil && !core.MissingProfiles(err) {
		a.update(func() {
			a.localNotice("config.toml could not be read, so the running settings stay as they are: " + err.Error())
		})
		return false
	}
	a.update(func() {
		a.reloadConfig(cfg)
		a.localNotice("config.toml changed on disk; settings reloaded.")
	})
	return true
}

// reloadConfig puts the settings that are safe to change while running into
// effect: theme and colours, the [desktop] keys, highlight words, ignore
// rules, typing, quiet events, catch-up, the key bindings file and (read on
// use) sharing, and the saved profiles. The history log and the credential
// store are not touched; changing those takes a restart. Caller holds a.mgr.
func (a *App) reloadConfig(cfg core.Config) {
	a.reloads++
	a.adaptive.on = false
	if cfg.Desktop == nil {
		// A removed [desktop] table means defaults, not "keep what was set".
		cfg.Desktop = &core.DesktopSettings{}
	}
	a.mgr.Prefs = prefsOf(cfg)
	a.applyScrollback(a.mgr.Prefs.Scrollback)
	a.applyConfig(cfg)
	a.loadKeybindings()
	for _, note := range a.startupNotes {
		a.localNotice(note)
	}
	a.startupNotes = nil
	a.syncProfiles()
}

// configCommand is /config: open config.toml in the default editor, or with
// "path" say where it is.
func (a *App) configCommand(arg string) {
	path, err := core.ConfigPath()
	if err != nil {
		a.localNotice("Cannot find the configuration directory: " + err.Error())
		return
	}
	switch strings.ToLower(strings.TrimSpace(arg)) {
	case "path":
		a.localNotice(path)
		return
	case "":
	default:
		a.localNotice("Usage: /config [path]")
		return
	}
	if _, err := os.Stat(path); err != nil {
		a.localNotice("There is no config.toml yet (" + path + "). Change a setting and it is created.")
		return
	}
	if err := openFile(path); err != nil {
		a.localNotice("Could not open " + path + ": " + err.Error())
		return
	}
	a.localNotice("Opening " + path + ". Edits are picked up while Irkki runs.")
}

// openFile is a variable so tests do not start an editor.
var openFile = openurl.OpenFile
