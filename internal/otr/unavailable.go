//go:build !libotr || !cgo

package otr

func newDriver(string, string) (driver, error) { return nil, ErrUnavailable }
