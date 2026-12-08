package core

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/rnocx/irkki/internal/credentials"
	"os"
	"path/filepath"
	"strconv"
)

// Bind credentials to their destination as well as the saved profile. Editing a
// server or SSH identity must never forward its previous password elsewhere.
func CredentialKey(p Profile, ssh bool) string {
	var scope any = []any{p.Backend, p.Bouncer, p.Address, p.SASLUser, p.DisableTLS, p.TLSName, p.CAFile}
	kind := "account"
	if ssh {
		kind = "ssh"
		scope = []any{p.SSHHost, p.SSHPort, p.SSHAuth, p.SSHKey, p.SSHKnownHosts}
	}
	data, _ := json.Marshal(scope)
	sum := sha256.Sum256(data)
	return p.ID + ":" + kind + ":" + hex.EncodeToString(sum[:])
}

func PrepareCredentials(store credentials.Store, old Profile, p *Profile, password *string, connect bool) error {
	change, err := StageCredentials(store, old, p, password, connect)
	if err != nil {
		return err
	}
	return change.Commit()
}

type credentialBackup struct {
	key, value string
	exists     bool
}

// CredentialChange keeps the old secrets until the profile is saved.
// Commit and Rollback access the store, so run them off the UI goroutine.
type CredentialChange struct {
	store    credentials.Store
	writes   []credentialBackup
	obsolete []string
	unlock   func()
}

func (c *CredentialChange) release() {
	if c.unlock != nil {
		c.unlock()
		c.unlock = nil
	}
}

// Rollback restores keys changed during preparation after a failed profile save.
func (c *CredentialChange) Rollback() error {
	defer c.release()
	var result error
	for i := len(c.writes) - 1; i >= 0; i-- {
		old := c.writes[i]
		var err error
		if old.exists {
			err = c.store.Set(old.key, old.value)
		} else {
			err = c.store.Delete(old.key)
			if errors.Is(err, credentials.ErrNotFound) {
				err = nil
			}
		}
		if err != nil {
			result = errors.Join(result, fmt.Errorf("cannot restore previous credentials: %w", err))
		}
	}
	c.writes = nil
	c.obsolete = nil
	return result
}

// Commit removes obsolete keys after the profile has been saved.
func (c *CredentialChange) Commit() error {
	defer c.release()
	c.writes = nil
	var result error
	for _, key := range c.obsolete {
		if err := c.store.Delete(key); err != nil && !errors.Is(err, credentials.ErrNotFound) {
			result = errors.Join(result, fmt.Errorf("profile saved, but cannot remove old credentials: %w", err))
		}
	}
	c.obsolete = nil
	return result
}

// StageCredentials checks and saves new secrets while keeping the old ones.
// Call Commit after saving the profile, or Rollback if saving fails.
func StageCredentials(store credentials.Store, old Profile, p *Profile, password *string, connect bool) (_ *CredentialChange, err error) {
	change := &CredentialChange{store: store}
	if p.RememberPassword || p.RememberSSH || old.RememberPassword || old.RememberSSH {
		// Share the lock between terminal and desktop processes. Hold it until
		// the profile is saved so a failed save cannot undo another editor's
		// password change.
		path := filepath.Join(os.TempDir(), "irkki-credentials-"+strconv.Itoa(os.Getuid()))
		change.unlock, err = lockSettings(path)
		if err != nil {
			return nil, fmt.Errorf("saved passwords are busy: %w", err)
		}
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, change.Rollback())
		}
	}()
	if old.ID != "" && CredentialKey(old, false) != CredentialKey(*p, false) {
		p.Password = ""
	}
	if *password == "" && p.Password != "" && !p.RememberPassword {
		*password = p.Password // written in config.toml
	}
	for _, ssh := range []bool{false, true} {
		remember, previous := p.RememberPassword, old.RememberPassword
		value := password
		label := "account password"
		if ssh {
			remember, previous = p.RememberSSH, old.RememberSSH
			value = &p.SSHSecret
			label = "SSH secret"
		}
		key, oldKey := CredentialKey(*p, ssh), CredentialKey(old, ssh)
		if store == nil && (remember || previous) {
			return nil, errors.New("saved-password store is unavailable")
		}
		if *value == "" && previous && key == oldKey && (remember || connect) {
			saved, err := store.Get(key)
			if err != nil {
				return nil, fmt.Errorf("cannot read saved %s; unlock your keychain or saved-password file, or enter it again: %w", label, err)
			}
			*value = saved
		}
		if remember && *value == "" {
			return nil, fmt.Errorf("enter the %s before saving it", label)
		}

	}
	if connect {
		if (p.Backend == "weechat" || IsInjectedBackend(p.Backend)) && *password == "" {
			if IsInjectedBackend(p.Backend) {
				return nil, errors.New("enter an Injected API token (Account settings, API tokens)")
			}
			return nil, errors.New("enter the relay password")
		}
		if p.Backend != "weechat" && !IsInjectedBackend(p.Backend) && (p.SASLUser == "") != (*password == "") {
			return nil, errors.New("enter both the account username and password")
		}
	}
	for _, ssh := range []bool{false, true} {
		remember, previous := p.RememberPassword, old.RememberPassword
		value, label := password, "account password"
		if ssh {
			remember, previous = p.RememberSSH, old.RememberSSH
			value = &p.SSHSecret
			label = "SSH secret"
		}
		key, oldKey := CredentialKey(*p, ssh), CredentialKey(old, ssh)
		if remember && *value != "" {
			prior, err := store.Get(key)
			if err != nil && !errors.Is(err, credentials.ErrNotFound) {
				return nil, fmt.Errorf("cannot read previous %s: %w", label, err)
			}
			change.writes = append(change.writes, credentialBackup{key: key, value: prior, exists: err == nil})
			if err := store.Set(key, *value); err != nil {
				return nil, fmt.Errorf("cannot save %s: %w", label, err)
			}
			saved, err := store.Get(key)
			if err != nil {
				return nil, fmt.Errorf("saved %s could not be read back; unlock your keychain or saved-password file: %w", label, err)
			}
			if saved != *value {
				return nil, fmt.Errorf("saved %s failed verification; enter it again", label)
			}
		} else if remember {
			return nil, fmt.Errorf("enter the %s before saving it", label)
		}
		if previous && (!remember || key != oldKey) {
			change.obsolete = append(change.obsolete, oldKey)
		}
	}
	return change, nil
}

// CredentialHint describes reuse without retrieving a secret merely to display
// a connection form. Typed replacement credentials remain ordinary field input.
func CredentialHint(saved, current Profile, ssh bool) string {
	remembered := saved.RememberPassword
	if ssh {
		remembered = saved.RememberSSH
	}
	if saved.ID == "" || !remembered {
		return ""
	}
	if CredentialKey(saved, ssh) != CredentialKey(current, ssh) {
		return "Connection changed. Enter new credentials"
	}
	return "Saved in Keychain, leave blank to reuse"
}
