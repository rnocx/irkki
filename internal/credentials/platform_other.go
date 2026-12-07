//go:build !darwin

package credentials

import "github.com/zalando/go-keyring"

func platformGet(key string) (string, error) { return keyring.Get(service, key) }
func platformSet(key, value string) error    { return keyring.Set(service, key, value) }
func platformDelete(key string) error        { return keyring.Delete(service, key) }
