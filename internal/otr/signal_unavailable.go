//go:build !libsignal || !cgo

package otr

// SignalAvailable reports whether this build can speak the Signal protocol.
func SignalAvailable() bool { return false }

func newSignalDriver(string, string) (driver, error) { return nil, ErrSignalUnavailable }
