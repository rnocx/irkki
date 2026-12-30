//go:build !noweb

package relayapi

import (
	"net"
	"net/http"
	"net/netip"
	"slices"
	"time"
)

// Login is one attempt to sign in. It never carries the password or token.
type Login struct {
	At             time.Time
	Source, Result string
}

const (
	maxLogins      = 100
	maxSources     = 256
	maxFailures    = 30 // per minute across the listener
	freeFailures   = 3
	failureForgets = 15 * time.Minute
)

type failures struct {
	count      int
	next, last time.Time
}

// client is the address an attempt is counted against. With TrustProxy, a
// loopback peer is a proxy that reports the client in X-Forwarded-For.
func (s *Server) client(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return "unknown"
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return "unknown"
	}
	if values := r.Header.Values("X-Forwarded-For"); s.trustProxy && peer.Unmap().IsLoopback() && len(values) == 1 {
		if client, err := netip.ParseAddr(values[0]); err == nil && client.Zone() == "" {
			return client.Unmap().String()
		}
	}
	return peer.Unmap().String()
}

// throttled and failed are called with the login slot held.
func (s *Server) throttled(source string, now time.Time) bool {
	for len(s.attempts) > 0 && now.Sub(s.attempts[0]) >= time.Minute {
		s.attempts = s.attempts[1:]
	}
	return len(s.attempts) >= maxFailures || now.Before(s.failures[source].next)
}

func (s *Server) failed(source string, now time.Time) {
	s.attempts = append(s.attempts, now)
	if len(s.failures) >= maxSources {
		clear(s.failures)
	}
	f := s.failures[source]
	if now.Sub(f.last) >= failureForgets {
		f.count = 0
	}
	f.count++
	f.last = now
	if f.count >= freeFailures {
		f.next = now.Add(min(time.Minute, 2*time.Second<<min(f.count-freeFailures, 5)))
	}
	s.failures[source] = f
}

// record keeps a bounded history. It runs after the login slot is released, so
// the listener's callback may block.
func (s *Server) record(event Login) {
	s.mu.Lock()
	n := len(s.logins)
	// Retries against a delay would otherwise push everything else out.
	repeat := event.Result == "throttled" && n > 0 && s.logins[n-1].Result == event.Result && s.logins[n-1].Source == event.Source
	if !repeat {
		if n >= maxLogins {
			s.logins = slices.Delete(s.logins, 0, 1)
		}
		s.logins = append(s.logins, event)
	}
	s.mu.Unlock()
	if !repeat && s.onLogin != nil {
		s.onLogin(event)
	}
}

// Logins lists recent attempts, newest first.
func (s *Server) Logins() []Login {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rows := slices.Clone(s.logins)
	slices.Reverse(rows)
	return rows
}
