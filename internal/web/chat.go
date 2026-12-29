package web

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/webbridge"
	"golang.org/x/net/websocket"
)

//go:embed assets/chat.js
var chatJS string

//go:embed assets/chat.css
var chatCSS string

// The socket carries only revision numbers. Each fetch replaces the network
// index and the selected channel atomically, even after a missed revision.
func (a *auth) chat(w http.ResponseWriter, r *http.Request) {
	if r.Method == "POST" && r.URL.Path == "/api/v1/activity" {
		if a.findSession(r, false, true) == nil {
			http.Error(w, "Sign in first", 401)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method == "POST" && (r.URL.Path == "/api/v1/send" || r.URL.Path == "/api/v1/action") {
		a.send(w, r)
		return
	}
	if r.Method == "POST" && r.URL.Path == "/api/v1/upload" {
		a.upload(w, r)
		return
	}
	if r.Method != "GET" {
		http.Error(w, "Read only", 405)
		return
	}
	live := r.URL.Path == "/api/v1/live"
	if live && r.Header.Get("Origin") != a.origin {
		http.Error(w, "Forbidden", 403)
		return
	}
	s := a.findSession(r, false, false)
	if s == nil {
		http.Error(w, "Sign in first", 401)
		return
	}
	if a.source == nil {
		http.Error(w, "Session unavailable", 503)
		return
	}
	switch r.URL.Path {
	case "/api/v1/sharing":
		a.sharing.describe(w)
	case "/api/v1/live":
		if _, ok := w.(http.Hijacker); !ok {
			http.Error(w, "Upgrade required", 426)
			return
		}
		select {
		case a.streams <- struct{}{}:
			defer func() { <-a.streams }()
		default:
			http.Error(w, "Too many streams", 429)
			return
		}
		websocket.Handler(func(ws *websocket.Conn) { a.stream(s, ws) }).ServeHTTP(w, r)
	case "/api/v1/state":
		q := r.URL.Query()
		var network, buffer uint64
		if q.Has("network") || q.Has("buffer") {
			network, _ = strconv.ParseUint(q.Get("network"), 10, 64)
			buffer, _ = strconv.ParseUint(q.Get("buffer"), 10, 64)
			if network == 0 || buffer == 0 {
				http.Error(w, "Invalid selection", 400)
				return
			}
		}
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		stop := context.AfterFunc(s.ctx, cancel)
		defer stop()
		limit := 100
		if q.Has("limit") {
			limit, _ = strconv.Atoi(q.Get("limit"))
			if limit < 1 || limit > webbridge.MaxLines {
				http.Error(w, "Invalid history size", 400)
				return
			}
		}
		var snap webbridge.Snapshot
		var err error
		if q.Has("highlights") {
			reader, ok := a.source.(webbridge.HighlightReader)
			if !ok || q.Get("highlights") != "1" || network != 0 || q.Has("saved") {
				http.Error(w, "Invalid highlights request", 400)
				return
			}
			snap, err = reader.Highlights(ctx)
		} else if q.Has("saved") {
			reader, ok := a.source.(webbridge.SavedReader)
			count, _ := strconv.Atoi(q.Get("saved"))
			target, _ := strconv.ParseUint(q.Get("target"), 10, 64)
			if !ok || network == 0 || buffer == 0 || target == 0 || count < 1 || count > webbridge.MaxSaved {
				http.Error(w, "Invalid history request", 400)
				return
			}
			snap, err = reader.SavedView(ctx, network, buffer, target, count)
		} else {
			snap, err = a.source.View(ctx, network, buffer, limit)
		}
		if err != nil {
			http.Error(w, "Session unavailable", 503)
			return
		}
		if s.ctx.Err() != nil {
			http.Error(w, "Session ended", 401)
			return
		}
		snap.Style()
		for _, n := range snap.Networks {
			for i := range n.Buffers {
				b := &n.Buffers[i]
				b.Topic = appearance.Plain(b.Topic)
			}
		}
		w.Header().Set("X-Irkki-Session", s.id)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(snap)
	default:
		http.NotFound(w, r)
	}
}

func (a *auth) stream(s *session, ws *websocket.Conn) {
	ctx, cancel := context.WithCancel(s.ctx)
	defer cancel()
	ws.MaxPayloadBytes = 64
	// A client cannot submit commands. Any application frame ends the stream.
	go func() {
		var ignored []byte
		_ = websocket.Message.Receive(ws, &ignored)
		cancel()
	}()
	stop := context.AfterFunc(ctx, func() { _ = ws.SetDeadline(time.Now()) })
	defer stop()
	var revision uint64
	for {
		wait, finish := context.WithTimeout(ctx, 15*time.Second)
		next, err := a.source.Revision(wait, revision)
		finish()
		if errors.Is(err, context.DeadlineExceeded) {
			next = revision
		} else if err != nil {
			return
		}
		a.expire()
		if ctx.Err() != nil {
			return
		}
		_ = ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if websocket.JSON.Send(ws, next) != nil {
			return
		}
		revision = next
	}
}
