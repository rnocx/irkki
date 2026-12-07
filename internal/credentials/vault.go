package credentials

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/gofrs/flock"
	"golang.org/x/crypto/argon2"
)

// ErrLocked is returned while the encrypted file has not been unlocked with the
// master password. Callers ask for the password and retry; they must not wait
// for it inside Get/Set, which may run on any goroutine.
var ErrLocked = errors.New("saved passwords are locked; enter the master password")

// ErrWrongPassword means the master password did not open the file.
var ErrWrongPassword = errors.New("wrong master password")

const (
	vaultVersion = 1
	keyLen       = 32
	saltLen      = 16
	// Ceilings on what a file may ask for, so a corrupt or hostile file cannot
	// make unlocking allocate gigabytes.
	maxMemoryKiB = 1 << 20
	maxTime      = 20
	maxThreads   = 16
)

// KDF holds the Argon2id cost. It is stored in the file, so it can be raised
// later without breaking existing files.
type KDF struct {
	Time    uint32 `json:"time"`
	Memory  uint32 `json:"memory"` // KiB
	Threads uint8  `json:"threads"`
}

// DefaultKDF is deliberately slow enough to make guessing a master password
// expensive, and quick enough that unlocking feels instant.
var DefaultKDF = KDF{Time: 3, Memory: 64 * 1024, Threads: 4}

// envelope is the file on disk. Everything but the ciphertext is public, and is
// authenticated as additional data so it cannot be swapped out.
type envelope struct {
	Version int    `json:"version"`
	Cipher  string `json:"cipher"`
	KDFName string `json:"kdf"`
	KDF
	Salt  []byte `json:"salt"`
	Nonce []byte `json:"nonce"`
	Data  []byte `json:"data"`
}

func (e envelope) aad() []byte {
	return []byte(fmt.Sprintf("irkki-credentials|%d|%s|%s|%d|%d|%d|%s", e.Version, e.Cipher, e.KDFName, e.Time, e.Memory, e.Threads, base64.StdEncoding.EncodeToString(e.Salt)))
}

// Vault is a Store that keeps secrets in one encrypted file. It holds the
// derived key, never the master password, while unlocked.
type Vault struct {
	path string
	kdf  KDF

	mu      sync.Mutex
	key     []byte
	salt    []byte
	keyKDF  KDF // Parameters that derived key; kdf is the cost for the next rotation.
	entries map[string]string
}

// NewVault returns a vault for path. It reads nothing until Unlock.
func NewVault(path string) *Vault { return &Vault{path: path, kdf: DefaultKDF} }

// SetKDF changes the cost used for files created or re-encrypted from now on.
func (v *Vault) SetKDF(k KDF) { v.mu.Lock(); v.kdf = k; v.mu.Unlock() }

// Path is where the encrypted file lives.
func (v *Vault) Path() string { return v.path }

// Exists reports whether a vault file has been created.
func (v *Vault) Exists() bool {
	_, err := os.Stat(v.path)
	return err == nil
}

// Unlocked reports whether secrets can be read and written.
func (v *Vault) Unlocked() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.key != nil
}

// Create makes a new, empty vault protected by master. It never replaces an
// existing file.
func (v *Vault) Create(master string) error {
	if master == "" {
		return errors.New("the master password cannot be empty")
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	unlock, err := v.lockFile()
	if err != nil {
		return err
	}
	defer unlock()
	if _, err := os.Stat(v.path); err == nil {
		return errors.New("an encrypted password file already exists")
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	key := derive(master, salt, v.kdf)
	v.key, v.salt, v.entries = key, salt, map[string]string{}
	v.keyKDF = v.kdf
	if err := v.saveLocked(true); err != nil {
		v.lockLocked()
		return err
	}
	return nil
}

// Unlock opens the existing file with master.
func (v *Vault) Unlock(master string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	raw, err := os.ReadFile(v.path)
	if err != nil {
		return err
	}
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return errors.New("the encrypted password file is damaged")
	}
	if env.Version != vaultVersion || env.Cipher != "aes-256-gcm" || env.KDFName != "argon2id" {
		return fmt.Errorf("unsupported encrypted password file (version %d)", env.Version)
	}
	if env.Time == 0 || env.Time > maxTime || env.Memory == 0 || env.Memory > maxMemoryKiB || env.Threads == 0 || env.Threads > maxThreads || len(env.Salt) < 8 {
		return errors.New("the encrypted password file asks for unreasonable key settings")
	}
	key := derive(master, env.Salt, env.KDF)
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
	v.keyKDF = env.KDF
	v.kdf = env.KDF
	return nil
}

// Lock forgets the key and the secrets held in memory.
func (v *Vault) Lock() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.lockLocked()
}

func (v *Vault) lockLocked() {
	wipe(v.key)
	v.key, v.entries = nil, nil
}

// ChangePassword re-encrypts the vault under a new master password and a new
// salt. The vault must be unlocked, and current must match the old password.
func (v *Vault) ChangePassword(current, next string) error {
	if next == "" {
		return errors.New("the new master password cannot be empty")
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return ErrLocked
	}
	unlock, err := v.lockFile()
	if err != nil {
		return err
	}
	defer unlock()
	if err := v.reloadLocked(); err != nil {
		return err
	}
	check := derive(current, v.salt, v.keyKDF)
	valid := equalKeys(check, v.key)
	wipe(check)
	if !valid {
		return ErrWrongPassword
	}
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	oldKey, oldSalt, oldKDF := v.key, v.salt, v.keyKDF
	v.key, v.salt = derive(next, salt, v.kdf), salt
	v.keyKDF = v.kdf
	if err := v.saveLocked(false); err != nil {
		wipe(v.key)
		v.key, v.salt, v.keyKDF = oldKey, oldSalt, oldKDF
		return err
	}
	wipe(oldKey)
	return nil
}

func (v *Vault) Get(key string) (string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return "", ErrLocked
	}
	value, ok := v.entries[key]
	if !ok {
		return "", ErrNotFound
	}
	return value, nil
}

func (v *Vault) Set(key, value string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return ErrLocked
	}
	unlock, err := v.lockFile()
	if err != nil {
		return err
	}
	defer unlock()
	if err := v.reloadLocked(); err != nil {
		return err
	}
	previous, had := v.entries[key]
	v.entries[key] = value
	if err := v.saveLocked(false); err != nil {
		if had {
			v.entries[key] = previous
		} else {
			delete(v.entries, key)
		}
		return err
	}
	return nil
}

// Delete removes key. Removing a key that is not there is not an error.
func (v *Vault) Delete(key string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.key == nil {
		return ErrLocked
	}
	unlock, err := v.lockFile()
	if err != nil {
		return err
	}
	defer unlock()
	if err := v.reloadLocked(); err != nil {
		return err
	}
	previous, had := v.entries[key]
	if !had {
		return nil
	}
	delete(v.entries, key)
	if err := v.saveLocked(false); err != nil {
		v.entries[key] = previous
		return err
	}
	return nil
}

// saveLocked writes the whole vault with a fresh nonce. The file is replaced
// atomically, so a crash never leaves half of it.
func (v *Vault) saveLocked(create bool) error {
	plain, err := json.Marshal(v.entries)
	if err != nil {
		return err
	}
	defer wipe(plain)
	env := envelope{Version: vaultVersion, Cipher: "aes-256-gcm", KDFName: "argon2id", KDF: v.keyKDF, Salt: v.salt}
	env.Nonce = make([]byte, 12)
	if _, err := rand.Read(env.Nonce); err != nil {
		return err
	}
	aead, err := newGCM(v.key)
	if err != nil {
		return err
	}
	env.Data = aead.Seal(nil, env.Nonce, plain, env.aad())
	out, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(v.path, out, create)
}

// Keep the lock file in place: unlinking it can let another process lock a
// different inode while the original lock is still held.
func (v *Vault) lockFile() (func(), error) {
	if err := os.MkdirAll(filepath.Dir(v.path), 0700); err != nil {
		return nil, err
	}
	lock := flock.New(v.path + ".lock")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	ok, err := lock.TryLockContext(ctx, 10*time.Millisecond)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("saved passwords are busy; try again")
	}
	return func() { _ = lock.Unlock() }, nil
}

// reloadLocked runs under both locks before any edit. Never write a cached
// snapshot over another instance's changes, or reuse a key after rotation.
func (v *Vault) reloadLocked() error {
	raw, err := os.ReadFile(v.path)
	if err != nil {
		return err
	}
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return errors.New("the encrypted password file is damaged")
	}
	if env.Version != vaultVersion || env.Cipher != "aes-256-gcm" || env.KDFName != "argon2id" || env.KDF != v.keyKDF || !bytes.Equal(env.Salt, v.salt) {
		v.lockLocked()
		return ErrLocked
	}
	plain, err := open(v.key, env)
	if err != nil {
		return errors.New("the encrypted password file could not be authenticated; unlock it again")
	}
	defer wipe(plain)
	var entries map[string]string
	if err := json.Unmarshal(plain, &entries); err != nil || entries == nil {
		return errors.New("the encrypted password file is damaged")
	}
	v.entries = entries
	return nil
}

func derive(master string, salt []byte, k KDF) []byte {
	return argon2.IDKey([]byte(master), salt, k.Time, k.Memory, k.Threads, keyLen)
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func open(key []byte, env envelope) ([]byte, error) {
	aead, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	if len(env.Nonce) != aead.NonceSize() {
		return nil, errors.New("bad nonce")
	}
	return aead.Open(nil, env.Nonce, env.Data, env.aad())
}

func equalKeys(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	var diff byte
	for i := range a {
		diff |= a[i] ^ b[i]
	}
	return diff == 0
}

func wipe(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

func writeAtomic(path string, data []byte, create bool) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".credentials-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	cleanup := func() { tmp.Close(); os.Remove(name) }
	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if create {
		// Linking the complete temporary file publishes it atomically without
		// replacing a file created by another writer.
		return os.Link(name, path)
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}
