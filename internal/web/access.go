package web

import (
	"fmt"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Access contains only display-safe metadata. Raw headers, session tokens and
// submitted form fields must never reach the terminal or login history.
type Access struct {
	ID, Client, Source, Result string
	At, Last                   time.Time
}
type LoginObserver interface{ WebLogin(Access) }

func clientName(agent string) string {
	browser, os := "Browser", "unknown OS"
	for _, v := range [][2]string{{"Edg/", "Edge"}, {"EdgiOS/", "Edge"}, {"EdgA/", "Edge"}, {"OPR/", "Opera"}, {"Firefox/", "Firefox"}, {"FxiOS/", "Firefox"}, {"Chrome/", "Chrome"}, {"CriOS/", "Chrome"}, {"Safari/", "Safari"}} {
		if strings.Contains(agent, v[0]) {
			browser = v[1]
			break
		}
	}
	for _, v := range [][2]string{{"Android", "Android"}, {"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Windows", "Windows"}, {"Macintosh", "macOS"}, {"CrOS", "ChromeOS"}, {"Linux", "Linux"}} {
		if strings.Contains(agent, v[0]) {
			os = v[1]
			break
		}
	}
	return browser + " / " + os
}

func (a *auth) sourceIP(r *http.Request) string {
	addr, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return "unknown"
	}
	peer := addr.Addr().Unmap().WithZone("")
	// Only a configured HTTPS proxy that overwrites this header may report a
	// single IP. Never use a supplied chain or identity header for authorization.
	if a.secure && a.proxyIP && peer.IsLoopback() {
		values := r.Header.Values("X-Forwarded-For")
		if len(values) == 1 {
			if forwarded, err := netip.ParseAddr(values[0]); err == nil && forwarded.Zone() == "" {
				return forwarded.Unmap().String()
			}
		}
	}
	return peer.String()
}

type attemptsByIP struct {
	failures   int
	next, last time.Time
}

const (
	maxEvents     = 100
	maxSources    = 256
	failureWindow = 15 * time.Minute
)

// Called under a.mu. Coalesce consecutive rejections of the same kind so that
// retries from one source don't evict the entire history.
func (a *auth) record(event Access) {
	if (event.Result == "Throttled" || event.Result == "Malformed") && len(a.events) > 0 {
		prev := a.events[len(a.events)-1]
		if prev.Result == event.Result && prev.Source == event.Source && event.At.Sub(prev.At) < time.Minute {
			return
		}
	}
	if len(a.events) >= maxEvents {
		a.events = slices.Delete(a.events, 0, 1)
	}
	a.events = append(a.events, event)
}

func (a *auth) delay(source string, now time.Time) time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !now.Before(a.reset) {
		a.reset = now.Add(time.Minute)
		a.attempts = 0
	}
	if a.closed || a.attempts >= 10 {
		return max(time.Second, a.reset.Sub(now))
	}
	if d := a.failures[source].next.Sub(now); d > 0 {
		return d
	}
	a.attempts++
	return 0
}

func (a *auth) failed(source string, now time.Time) time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return 0
	}
	if len(a.failures) >= maxSources {
		var oldest string
		for ip, b := range a.failures {
			if now.Sub(b.last) >= failureWindow {
				delete(a.failures, ip)
				continue
			}
			if oldest == "" || b.last.Before(a.failures[oldest].last) {
				oldest = ip
			}
		}
		if _, ok := a.failures[source]; !ok && len(a.failures) >= maxSources {
			delete(a.failures, oldest)
		}
	}
	b := a.failures[source]
	if now.Sub(b.last) >= failureWindow {
		b.failures = 0
	}
	b.failures++
	b.last = now
	var wait time.Duration
	if b.failures >= 3 {
		wait = min(time.Minute, 2*time.Second<<min(b.failures-3, 5))
		b.next = now.Add(wait)
	}
	a.failures[source] = b
	return wait
}

func retryMessage(w http.ResponseWriter, d time.Duration) string {
	seconds := int((d + time.Second - 1) / time.Second)
	w.Header().Set("Retry-After", strconv.Itoa(seconds))
	return fmt.Sprintf("Try again in %d seconds.", seconds)
}

func (s *Server) SessionDetails() []Access {
	a := s.auth
	a.mu.Lock()
	defer a.mu.Unlock()
	a.expireLocked(a.now())
	rows := make([]Access, 0, len(a.sessions))
	for _, v := range a.sessions {
		rows = append(rows, Access{ID: v.id, Client: v.client, Source: v.source, At: v.created, Last: v.last})
	}
	slices.SortFunc(rows, func(x, y Access) int { return y.Last.Compare(x.Last) })
	return rows
}

func (s *Server) Logins() []Access {
	s.auth.mu.Lock()
	defer s.auth.mu.Unlock()
	rows := slices.Clone(s.auth.events)
	slices.Reverse(rows)
	return rows
}
