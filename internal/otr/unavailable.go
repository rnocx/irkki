//go:build (!libotr && !libotrng) || !cgo

package otr

func newDriver(string, string) (driver, error) { return nil, ErrUnavailable }
