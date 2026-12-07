package ui

import (
	"encoding/json"
	"errors"
	"github.com/rnocx/irkki/internal/credentials"
	"strings"
	"testing"
)

type memoryCredentials struct {
	values  map[string]string
	failure error
	writes  int
}

func (m *memoryCredentials) Get(k string) (string, error) {
	if m.failure != nil {
		return "", m.failure
	}
	v, ok := m.values[k]
	if !ok {
		return "", credentials.ErrNotFound
	}
	return v, nil
}
func (m *memoryCredentials) Set(k, v string) error {
	if m.failure != nil {
		return m.failure
	}
	m.values[k] = v
	m.writes++
	return nil
}
func (m *memoryCredentials) Delete(k string) error {
	if m.failure != nil {
		return m.failure
	}
	delete(m.values, k)
	return nil
}

func TestSavedCredentialsLifecycle(t *testing.T) {
	store := &memoryCredentials{values: map[string]string{}}
	p := connectionProfile{ID: "one", Backend: "weechat", Address: "wss://relay.example/api", RememberPassword: true, RememberSSH: true, SSHHost: "user@jump", SSHAuth: "password", SSHSecret: "ssh-canary", RelayTOTP: "123456"}
	password := "relay-canary"
	if err := prepareCredentials(store, connectionProfile{}, &p, &password, false); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(p)
	for _, secret := range []string{"relay-canary", "ssh-canary", "123456"} {
		if strings.Contains(string(raw), secret) {
			t.Fatal("secret serialized")
		}
	}
	old := p
	p.SSHSecret = ""
	p.RelayTOTP = ""
	password = ""
	if err := prepareCredentials(store, old, &p, &password, true); err != nil {
		t.Fatal(err)
	}
	if password != "relay-canary" || p.SSHSecret != "ssh-canary" {
		t.Fatal("saved secrets not reused")
	}
	old = p
	p.RememberPassword = false
	p.RememberSSH = false
	password = ""
	p.SSHSecret = ""
	if err := prepareCredentials(store, old, &p, &password, false); err != nil {
		t.Fatal(err)
	}
	if len(store.values) != 0 {
		t.Fatal("opt-out retained secrets")
	}
}
func TestCredentialsNeverFollowChangedDestination(t *testing.T) {
	old := connectionProfile{ID: "one", Backend: "weechat", Address: "wss://old/api", RememberPassword: true}
	store := &memoryCredentials{values: map[string]string{credentialKey(old, false): "canary"}}
	p := old
	p.Address = "wss://new/api"
	password := ""
	if err := prepareCredentials(store, old, &p, &password, true); err == nil {
		t.Fatal("changed target reused secret")
	}
	if password != "" {
		t.Fatal("secret escaped original target")
	}
	password = "new-password"
	if err := prepareCredentials(store, old, &p, &password, true); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.values[credentialKey(old, false)]; ok {
		t.Fatal("old credential retained")
	}
	if store.values[credentialKey(p, false)] != "new-password" {
		t.Fatal("replacement not saved")
	}
}
func TestCredentialsFailureAndSaveWithoutPassword(t *testing.T) {
	p := connectionProfile{ID: "one", Backend: "weechat", Address: "wss://relay/api"}
	password := ""
	store := &memoryCredentials{values: map[string]string{}}
	if err := prepareCredentials(store, connectionProfile{}, &p, &password, false); err != nil {
		t.Fatal(err)
	}
	if err := prepareCredentials(store, p, &p, &password, true); err == nil {
		t.Fatal("connected without password")
	}
	p.RememberPassword = true
	password = "canary"
	store.failure = errors.New("vault locked")
	if err := prepareCredentials(store, connectionProfile{}, &p, &password, false); err == nil || strings.Contains(err.Error(), password) {
		t.Fatal("missing or unsafe vault error", err)
	}
	if store.writes != 0 {
		t.Fatal("failed operation saved data")
	}
}
