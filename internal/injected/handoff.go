package injected

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Handoff lets a user who is already signed in to the official web client pass
// their own session to Irkki without digging through developer tools. Irkki
// listens on a one-time loopback address; a short snippet, run in the browser
// on injected-irc.com, posts the page's session to it. Nothing is guessed or
// scraped: login, CAPTCHA and second factor stay in the official client, and
// the received session is verified with the official API before it is used.
type Handoff struct {
	listener net.Listener
	server   *http.Server
	nonce    string
	token    chan string
	once     sync.Once
	verify   func(ctx context.Context, token string) (ImportedSession, error)
}

// handoffVerify checks a received token against the official service.
func handoffVerify(ctx context.Context, token string) (ImportedSession, error) {
	client := &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return verifyCandidates(ctx, []string{token}, client, "https://injected-irc.com/api/me")
}

// StartHandoff opens the loopback listener. Close it when done or cancelled.
func StartHandoff() (*Handoff, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		ln.Close()
		return nil, err
	}
	h := &Handoff{listener: ln, nonce: hex.EncodeToString(raw), token: make(chan string, 1), verify: handoffVerify}
	mux := http.NewServeMux()
	mux.HandleFunc("/h", h.receive)
	h.server = &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, MaxHeaderBytes: 16 << 10}
	go h.server.Serve(ln)
	return h, nil
}

func (h *Handoff) Addr() string { return h.listener.Addr().String() }

// Snippet is the JavaScript to run on https://injected-irc.com while signed in
// (browser console, or saved as a bookmarklet with a "javascript:" prefix). It
// submits a form, so the token never appears in a URL or the browser history.
func (h *Handoff) Snippet() string {
	return fmt.Sprintf(`(t=>{if(!t)return alert('Sign in to Injected first');const f=document.createElement('form');f.method='POST';f.action='http://%s/h';for(const [k,v] of [['n','%s'],['t',t]]){const i=document.createElement('input');i.type='hidden';i.name=k;i.value=v;f.appendChild(i)}document.body.appendChild(f);f.submit()})(localStorage.getItem('injected_token'))`, h.Addr(), h.nonce)
}

func (h *Handoff) receive(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.Method != http.MethodPost || r.Host != h.Addr() {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	token := strings.TrimSpace(r.PostForm.Get("t"))
	if subtle.ConstantTimeCompare([]byte(r.PostForm.Get("n")), []byte(h.nonce)) != 1 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if token == "" || len(token) > 8192 || strings.ContainsAny(token, " \t\r\n\x00") {
		http.Error(w, "bad session", http.StatusBadRequest)
		return
	}
	accepted := false
	h.once.Do(func() { h.token <- token; accepted = true })
	if !accepted {
		http.Error(w, "already used", http.StatusConflict)
		return
	}
	fmt.Fprint(w, "<!doctype html><meta charset=utf-8><title>Irkki</title><body style='font:16px sans-serif;margin:3em'><h2>Irkki received your Injected session</h2><p>You can close this tab and return to Irkki.</p>")
}

// Wait blocks until a session arrives, then verifies it with the official
// service. The listener is closed before it returns.
func (h *Handoff) Wait(ctx context.Context) (ImportedSession, error) {
	defer h.Close()
	select {
	case token := <-h.token:
		return h.verify(ctx, token)
	case <-ctx.Done():
		return ImportedSession{}, errors.New("no session received; run the snippet again from a signed-in injected-irc.com page")
	}
}

func (h *Handoff) Close() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	h.server.Shutdown(ctx)
}
