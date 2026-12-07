package core

import (
	"errors"
	"time"

	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
)

// ReconnectDelay is the wait before reconnect attempt number attempt (0-based):
// 1s, 2s, 4s ... capped at 32s. Both frontends use it.
func ReconnectDelay(attempt int) time.Duration {
	return time.Second * time.Duration(1<<min(max(attempt, 0), 5))
}

// Decision is what a frontend does after a connection failure.
type Decision int

const (
	// ReconnectOff: reconnecting is disabled; stay offline.
	ReconnectOff Decision = iota
	// ReconnectDenied: the server rejected the credentials; retrying cannot help.
	ReconnectDenied
	// ReconnectRetry: wait Delay and dial again.
	ReconnectRetry
)

// Reconnector is the retry state of one connection. The zero value is ready.
type Reconnector struct{ Attempts int }

// AuthFailed reports whether err is a credential rejection from IRC or the
// relay (a relay TOTP prompt is also an auth error; callers check that first).
func AuthFailed(err error) bool {
	var auth *irc.AuthError
	var relayAuth *relay.AuthError
	return errors.As(err, &auth) || errors.As(err, &relayAuth)
}

// Next classifies a failure and, for ReconnectRetry, returns the delay and
// counts the attempt.
func (r *Reconnector) Next(err error, enabled bool) (Decision, time.Duration) {
	switch {
	case AuthFailed(err):
		return ReconnectDenied, 0
	case !enabled:
		return ReconnectOff, 0
	}
	delay := ReconnectDelay(r.Attempts)
	r.Attempts++
	return ReconnectRetry, delay
}

// Reset is called after a successful registration.
func (r *Reconnector) Reset() { r.Attempts = 0 }
