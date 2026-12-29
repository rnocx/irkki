package web

import (
	"context"
	"crypto/rand"
	_ "embed"
	"html/template"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/rnocx/irkki/internal/webbridge"
)

const (
	idleLimit     = 30 * time.Minute
	absoluteLimit = 24 * time.Hour
	maxSessions   = 32
)

type session struct {
	requests      []string
	sending       bool
	ctx           context.Context
	cancel        context.CancelFunc
	id            string
	created, last time.Time
}

type auth struct {
	source               webbridge.Session
	streams              chan struct{}
	origin, host, cookie string
	secure               bool
	verifier             Verifier
	now                  func() time.Time
	checks               chan struct{}

	mu       sync.Mutex
	closed   bool
	sessions map[string]*session
	attempts int
	reset    time.Time
}

func newAuth(origin string, v Verifier) *auth {
	scheme, host, _ := strings.Cut(origin, "://")
	a := &auth{streams: make(chan struct{}, 64), origin: origin, host: host, secure: scheme == "https", cookie: "irkki_web",
		verifier: v, now: time.Now, checks: make(chan struct{}, 2), sessions: make(map[string]*session)}
	if a.secure {
		a.cookie = "__Host-irkki_web"
	}
	return a
}

func (a *auth) expireLocked(now time.Time) {
	for token, s := range a.sessions {
		if now.Sub(s.last) >= idleLimit || now.Sub(s.created) >= absoluteLimit {
			s.cancel()
			delete(a.sessions, token)
		}
	}
}

func (a *auth) expire() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.expireLocked(a.now())
}

func (a *auth) ids() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.expireLocked(a.now())
	var ids []string
	for _, s := range a.sessions {
		ids = append(ids, s.id)
	}
	slices.Sort(ids)
	return ids
}

func (a *auth) revoke(id string) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	count := 0
	for token, s := range a.sessions {
		if id == "all" || s.id == id {
			s.cancel()
			delete(a.sessions, token)
			count++
		}
	}
	return count
}

func (a *auth) close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.closed = true
	for _, s := range a.sessions {
		s.cancel()
	}
	clear(a.sessions)
}

func (a *auth) allow() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	if !now.Before(a.reset) {
		a.reset = now.Add(time.Minute)
		a.attempts = 0
	}
	if a.closed || a.attempts >= 10 {
		return false
	}
	a.attempts++
	return true
}

func (a *auth) setCookie(w http.ResponseWriter, value string, age int) {
	http.SetCookie(w, &http.Cookie{Name: a.cookie, Value: value, Path: "/", MaxAge: age,
		HttpOnly: true, Secure: a.secure, SameSite: http.SameSiteStrictMode})
}

func (a *auth) login(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if r.ParseForm() != nil || len(r.PostForm["password"]) != 1 || len(r.PostForm.Get("password")) > 1024 {
		showPage(w, 400, "", "Enter your web password again.")
		return
	}
	select {
	case a.checks <- struct{}{}:
		defer func() { <-a.checks }()
	default:
		showPage(w, 429, "", "Too many attempts. Try again in a minute.")
		return
	}
	if !a.allow() {
		showPage(w, 429, "", "Too many attempts. Try again in a minute.")
		return
	}
	if !a.verifier.matches(r.PostForm.Get("password")) {
		showPage(w, 401, "", "Incorrect password. Try again.")
		return
	}
	token := rand.Text()
	a.mu.Lock()
	now := a.now()
	a.expireLocked(now)
	if a.closed || r.Context().Err() != nil || len(a.sessions) >= maxSessions {
		a.mu.Unlock()
		showPage(w, 503, "", "Sign-in unavailable. Check /web sessions in the terminal.")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.sessions[token] = &session{ctx: ctx, cancel: cancel, id: rand.Text()[:12], created: now, last: now}
	a.mu.Unlock()
	a.setCookie(w, token, 0)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (a *auth) findSession(r *http.Request, logout, touch bool) *session {
	c, err := r.Cookie(a.cookie)
	if err != nil {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	a.expireLocked(now)
	s := a.sessions[c.Value]
	if s == nil {
		return nil
	}
	if logout {
		s.cancel()
		delete(a.sessions, c.Value)
	} else if touch {
		s.last = now
	}
	return s
}

func (a *auth) sessionID(r *http.Request, logout bool) string {
	if s := a.findSession(r, logout, true); s != nil {
		return s.id
	}
	return ""
}

//go:embed page.html
var pageHTML string

//go:embed web.css
var stylesheet string

var page = template.Must(template.New("session").Parse(pageHTML))

func showPage(w http.ResponseWriter, status int, id, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = page.Execute(w, struct{ ID, Error string }{id, message})
}

func (a *auth) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	const policy = "default-src 'none'; img-src data: https:; style-src 'self'; script-src 'self'; connect-src 'self'; form-action 'self'; " +
		"frame-ancestors 'none'; base-uri 'none'"
	w.Header().Set("Content-Security-Policy", policy)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "same-origin")
	origins := r.Header.Values("Origin")
	if r.Host != a.host || len(origins) > 1 || (len(origins) == 1 && origins[0] != a.origin) ||
		(r.Method != "GET" && len(origins) != 1) {
		http.Error(w, "Forbidden", 403)
		return
	}
	switch {
	case r.Method == "GET" && r.URL.Path == "/chat.js":
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		io.WriteString(w, chatJS)
	case r.Method == "GET" && r.URL.Path == "/chat.css":
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		io.WriteString(w, chatCSS)
	case strings.HasPrefix(r.URL.Path, "/api/v1/"):
		a.chat(w, r)
	case r.Method == "POST" && r.URL.Path == "/login":
		a.login(w, r)
	case r.Method == "POST" && r.URL.Path == "/logout":
		if a.sessionID(r, true) == "" {
			showPage(w, 401, "", "Your session ended. Sign in again.")
			return
		}
		a.setCookie(w, "", -1)
		http.Redirect(w, r, "/", http.StatusSeeOther)
	case r.Method == "GET" && r.URL.Path == "/web.css":
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		io.WriteString(w, stylesheet)
	case r.Method == "GET" && r.URL.Path == "/":
		showPage(w, 200, a.sessionID(r, false), "")
	default:
		http.NotFound(w, r)
	}
}
