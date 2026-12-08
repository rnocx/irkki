package core

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/credentials"
)

type corruptVault struct{}

func (corruptVault) Get(string) (string, error) { return "different-value", nil }
func (corruptVault) Set(string, string) error   { return nil }
func (corruptVault) Delete(string) error        { return nil }
func TestCredentialSaveMustReadBackCorrectly(t *testing.T) {
	p := Profile{ID: "one", Backend: "injected-api", Address: "injected-irc.com:443", RememberPassword: true, AccountName: "alice"}
	secret := "secret-canary"
	err := PrepareCredentials(corruptVault{}, Profile{}, &p, &secret, false)
	if err == nil || !strings.Contains(err.Error(), "verification") || strings.Contains(err.Error(), secret) {
		t.Fatal("save verification failed", err)
	}
}

type credentialMemory struct {
	values  map[string]string
	failKey string
}

func (s *credentialMemory) Get(key string) (string, error) {
	if value, ok := s.values[key]; ok {
		return value, nil
	}
	return "", credentials.ErrNotFound
}

func (s *credentialMemory) Set(key, value string) error {
	if key == s.failKey {
		return errors.New("credential write failed")
	}
	s.values[key] = value
	return nil
}

func (s *credentialMemory) Delete(key string) error {
	delete(s.values, key)
	return nil
}

func TestConfigPasswordDoesNotFollowChangedDestination(t *testing.T) {
	old := Profile{ID: "one", Address: "irc.original:6697", SASLUser: "alice", Password: "old-secret"}
	for _, typed := range []string{"", "replacement"} {
		p := old
		p.Address = "irc.other:6697"
		secret := typed
		err := PrepareCredentials(nil, old, &p, &secret, true)
		if typed == "" && err == nil {
			t.Fatal("changed destination accepted the old config password")
		}
		if typed != "" && err != nil {
			t.Fatal(err)
		}
		if secret != typed || p.Password != "" {
			t.Fatal("config password survived the destination change")
		}
	}
}

func TestStagedCredentialsSurviveProfileSaveFailure(t *testing.T) {
	old := Profile{ID: "one", Name: "original", Address: "irc.original:6697", SASLUser: "alice", RememberPassword: true}
	for _, move := range []bool{false, true} {
		t.Run(map[bool]string{false: "same key", true: "new key"}[move], func(t *testing.T) {
			p := old
			p.Name = "edited"
			if move {
				p.Address = "irc.new:6697"
			}
			store := &credentialMemory{values: map[string]string{CredentialKey(old, false): "original-secret"}}
			secret := "replacement"
			change, err := StageCredentials(store, old, &p, &secret, true)
			if err != nil {
				t.Fatal(err)
			}
			disk := old
			disk.Name = "concurrent"
			disk.Address = "irc.concurrent:6697"
			if _, err := MergeProfiles([]Profile{old}, []Profile{p}, []Profile{disk}); err == nil {
				t.Fatal("expected profile conflict")
			}
			if err := change.Rollback(); err != nil {
				t.Fatal(err)
			}
			if value, _ := store.Get(CredentialKey(old, false)); value != "original-secret" || len(store.values) != 1 {
				t.Fatal("failed profile save lost or retained changed credentials")
			}
		})
	}
}

func TestStagedCredentialCommitRemovesOldKey(t *testing.T) {
	old := Profile{ID: "one", Address: "irc.original:6697", RememberPassword: true}
	p := old
	p.Address = "irc.new:6697"
	store := &credentialMemory{values: map[string]string{CredentialKey(old, false): "old"}}
	secret := "new"
	change, err := StageCredentials(store, old, &p, &secret, false)
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := store.Get(CredentialKey(old, false)); value != "old" {
		t.Fatal("staging removed the working credential")
	}
	if err := change.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(CredentialKey(old, false)); !errors.Is(err, credentials.ErrNotFound) {
		t.Fatal("commit retained the obsolete credential")
	}
}

func TestSSHCredentialFailureRollsBackAccountWrite(t *testing.T) {
	old := Profile{ID: "one", Address: "irc.original:6697", RememberPassword: true}
	p := old
	p.RememberSSH, p.SSHHost, p.SSHSecret = true, "jump", "ssh-secret"
	store := &credentialMemory{
		values:  map[string]string{CredentialKey(old, false): "original"},
		failKey: CredentialKey(p, true),
	}
	secret := "replacement"
	if _, err := StageCredentials(store, old, &p, &secret, false); err == nil {
		t.Fatal("expected SSH credential failure")
	}
	if value, _ := store.Get(CredentialKey(old, false)); value != "original" || len(store.values) != 1 {
		t.Fatal("partial failure did not restore original account credentials")
	}
}

func TestPasswordFromConfigFileIsUsedWhenNothingIsTyped(t *testing.T) {
	p := Profile{ID: "a", Backend: "irc", Address: "irc.example.org:6697", SASLUser: "al", Password: "from-config"}
	pw := ""
	if err := PrepareCredentials(nil, Profile{}, &p, &pw, true); err != nil || pw != "from-config" {
		t.Fatalf("pw %q err %v", pw, err)
	}
	typed := "typed"
	if err := PrepareCredentials(nil, Profile{}, &p, &typed, true); err != nil || typed != "typed" {
		t.Fatalf("typed password replaced: %q", typed)
	}
	cfg := Config{Profiles: []Profile{p}}
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := saveConfigAt(path, cfg); err != nil {
		t.Fatal(err)
	}
	got, _ := loadConfigAt(path)
	if got.Profiles[0].Password != "from-config" {
		t.Fatal("password not kept in config.toml")
	}
}
