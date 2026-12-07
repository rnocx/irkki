// Package credentials stores secrets in the operating system credential store,
// or, where there is none, in a file encrypted with a master password.
package credentials

import (
	"errors"
	"github.com/zalando/go-keyring"
	"time"
)

var ErrNotFound = keyring.ErrNotFound

type Store interface {
	Get(string) (string, error)
	Set(string, string) error
	Delete(string) error
}

type OS struct{}

const service = "local.irkki.credentials"

func (OS) Get(key string) (string, error) { return platformGet(key) }
func (OS) Set(key, value string) error    { return platformSet(key, value) }
func (OS) Delete(key string) error {
	err := platformDelete(key)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

// OSAvailable reports whether the operating system credential store answers.
// It asks for an item that does not exist, which neither prompts nor changes
// anything: a working store says "not found", a missing one (no keychain
// service, no D-Bus session) fails, and a stuck one is given up on after timeout.
func OSAvailable(timeout time.Duration) bool {
	done := make(chan bool, 1)
	go func() {
		_, err := platformGet("irkki-availability-probe")
		done <- err == nil || errors.Is(err, ErrNotFound)
	}()
	select {
	case ok := <-done:
		return ok
	case <-time.After(timeout):
		return false
	}
}
