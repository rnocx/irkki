package credentials

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
)

// Key is the derived key of an unlocked vault, so that a restart in place can
// open it again without asking for the master password. It must only be kept
// in memory.
func (v *Vault) Key() ([]byte, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return slices.Clone(v.key), v.key != nil
}

// UnlockKey opens the vault with a key from Key. It fails if the master
// password has been changed since.
func (v *Vault) UnlockKey(key []byte) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	raw, err := os.ReadFile(v.path)
	if err != nil {
		return err
	}
	var env envelope
	if json.Unmarshal(raw, &env) != nil || env.Version != vaultVersion || env.Cipher != "aes-256-gcm" || env.KDFName != "argon2id" {
		return errors.New("the encrypted password file can't be read")
	}
	key = slices.Clone(key)
	plain, err := open(key, env)
	if err != nil {
		wipe(key)
		return ErrWrongPassword
	}
	defer wipe(plain)
	entries := map[string]string{}
	if err := json.Unmarshal(plain, &entries); err != nil || entries == nil {
		wipe(key)
		return errors.New("the encrypted password file is damaged")
	}
	v.lockLocked()
	v.key, v.salt, v.entries = key, env.Salt, entries
	v.keyKDF, v.kdf = env.KDF, env.KDF
	return nil
}
