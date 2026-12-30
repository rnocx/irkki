//go:build !libotr || !cgo

package otr

func newDriver(string, string) (driver, error) { return nil, ErrUnavailable }

// Available reports whether this build can run OTRv3.
func Available() bool { return false }
