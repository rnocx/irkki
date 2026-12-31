// Package remote is what the terminal and desktop clients share as guests of an
// Irkki relay: saved remotes, the host's window turned into buffer entries, and
// the choice of which shared chat carries a command.
package remote

import (
	"encoding/json"
	"errors"
	"maps"
	"regexp"
	"slices"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
)

// NamePattern is what a saved remote may be called.
var NamePattern = regexp.MustCompile("^[A-Za-z0-9_-]{1,48}$")

// ValidName reports whether a remote may be called this.
func ValidName(name string) bool { return NamePattern.MatchString(name) }

// ValidPassword reports whether a relay password has a length a host accepts.
func ValidPassword(password string) bool { return len(password) >= 12 && len(password) <= 1024 }

// Key is where a remote's address and password are kept in the password store.
func Key(name string) string { return "irkki:remote:v1:" + name }

// ID is the ID of the network a remote is shown as.
func ID(name string) string { return "remote:" + name }

// Login is stored as one credential, so changing a URL can never reuse the old
// host's password. Its field names are part of the stored format.
type Login struct {
	URL, Password string
	AllowPlain    bool
}

// Profile is the connection a saved remote makes.
func Profile(name string, login Login) core.Profile {
	return core.Profile{ID: ID(name), Backend: "irkki", Name: name, Address: login.URL, DisableTLS: login.AllowPlain, Reconnect: true}
}

// Names lists the saved remotes.
func Names(cfg core.Config) []string {
	return slices.DeleteFunc(slices.Sorted(maps.Keys(cfg.RemoteAutoconnect)), func(name string) bool { return !ValidName(name) })
}

// Load reads a remote's address and password.
func Load(store credentials.Store, name string) (Login, error) {
	var login Login
	data, err := store.Get(Key(name))
	if err == nil {
		err = json.Unmarshal([]byte(data), &login)
	}
	if err == nil && login.Password == "" {
		err = errors.New("the saved remote has no password")
	}
	return login, err
}

// SaveIndex records a remote's name in the configuration, with whether the
// terminal client connects it when it starts, or drops it.
func SaveIndex(name string, auto, remove bool) error {
	return core.UpdateConfig(func(cfg *core.Config) error {
		if remove {
			delete(cfg.RemoteAutoconnect, name)
			setDesktopAutoconnect(cfg, name, false)
			return nil
		}
		if cfg.RemoteAutoconnect == nil {
			cfg.RemoteAutoconnect = make(map[string]bool)
		}
		cfg.RemoteAutoconnect[name] = auto
		return nil
	})
}

// SetDesktopAutoconnect says whether the desktop client connects a remote when
// it starts. It is kept apart from the terminal's setting.
func SetDesktopAutoconnect(name string, on bool) error {
	return core.UpdateConfig(func(cfg *core.Config) error {
		if _, saved := cfg.RemoteAutoconnect[name]; !saved && on {
			return errors.New("save the remote first")
		}
		setDesktopAutoconnect(cfg, name, on)
		return nil
	})
}

func setDesktopAutoconnect(cfg *core.Config, name string, on bool) {
	if cfg.Desktop == nil {
		if !on {
			return
		}
		cfg.Desktop = &core.DesktopSettings{}
	}
	list := slices.DeleteFunc(slices.Clone(cfg.Desktop.RemoteAutoconnect), func(other string) bool { return other == name })
	if on {
		list = append(list, name)
		slices.Sort(list)
	}
	cfg.Desktop.RemoteAutoconnect = list
}

// Save stores a remote. Automatic login is turned off in both clients before
// the destination is replaced, and put back as it was if the store fails.
func Save(store credentials.Store, name string, login Login) error {
	data, err := json.Marshal(login)
	if err != nil {
		return err
	}
	var terminal, desktop, existed bool
	if err = core.UpdateConfig(func(cfg *core.Config) error {
		terminal, existed = cfg.RemoteAutoconnect[name]
		desktop = cfg.Desktop != nil && slices.Contains(cfg.Desktop.RemoteAutoconnect, name)
		if cfg.RemoteAutoconnect == nil {
			cfg.RemoteAutoconnect = make(map[string]bool)
		}
		cfg.RemoteAutoconnect[name] = false
		setDesktopAutoconnect(cfg, name, false)
		return nil
	}); err != nil {
		return err
	}
	if err = store.Set(Key(name), string(data)); err != nil {
		_ = core.UpdateConfig(func(cfg *core.Config) error {
			if !existed {
				delete(cfg.RemoteAutoconnect, name)
				return nil
			}
			cfg.RemoteAutoconnect[name] = terminal
			setDesktopAutoconnect(cfg, name, desktop)
			return nil
		})
	}
	return err
}

// Remove forgets a remote, its password first.
func Remove(store credentials.Store, name string) error {
	if err := store.Delete(Key(name)); err != nil {
		return err
	}
	return SaveIndex(name, false, true)
}
