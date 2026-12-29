package web

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"slices"
	"time"

	"github.com/rnocx/irkki/internal/webbridge"
)

func (a *auth) send(w http.ResponseWriter, r *http.Request) {
	s := a.findSession(r, false, true)
	if s == nil || r.Header.Get("X-Irkki-Session") != s.id {
		http.Error(w, "Session changed", 401)
		return
	}
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	key := r.Header.Get("Idempotency-Key")
	var execute func(context.Context) error
	var m webbridge.Send
	var action webbridge.Action
	var whois []string
	var payload interface{ Valid() bool }
	if r.URL.Path == "/api/v1/action" {
		controller, ok := a.source.(webbridge.Controller)
		if !ok {
			http.Error(w, "Read only", 403)
			return
		}
		payload = &action
		execute = func(ctx context.Context) error {
			if action.Kind == "whois" {
				provider, ok := a.source.(webbridge.WhoisProvider)
				if !ok {
					return webbridge.ErrTarget
				}
				var err error
				whois, err = provider.Whois(ctx, action)
				return err
			}
			return controller.Act(ctx, action)
		}
	} else {
		sender, ok := a.source.(webbridge.Sender)
		if !ok {
			http.Error(w, "Read only", 403)
			return
		}
		payload = &m
		execute = func(ctx context.Context) error { return sender.Send(ctx, m) }
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	d.DisallowUnknownFields()
	if kind != "application/json" || len(key) < 16 || len(key) > 64 || d.Decode(payload) != nil || d.Decode(new(any)) != io.EOF || !payload.Valid() {
		if payload == &action {
			http.Error(w, "Invalid action, channel or nickname", 400)
		} else {
			http.Error(w, "Enter one line of chat without commands", 400)
		}
		return
	}
	if !a.beginRequest(s, key) {
		http.Error(w, "Another send is pending or this request was already handled", 409)
		return
	}
	defer a.finishRequest(s)
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	stop := context.AfterFunc(s.ctx, cancel)
	defer stop()
	if s.ctx.Err() != nil {
		http.Error(w, "Session ended", 401)
		return
	}
	err := execute(ctx)
	switch {
	case err == nil && action.Kind == "whois":
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(whois)
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, webbridge.ErrTarget):
		http.Error(w, "Conversation changed or unavailable. Check your destination.", 409)
	case errors.Is(err, webbridge.ErrText):
		http.Error(w, "Message too long or invalid", 400)
	case errors.Is(err, webbridge.ErrConfirm):
		http.Error(w, "Send this long message in multiple parts?", 422)
	default:
		http.Error(w, "Delivery uncertain. Check the channel before sending again.", 502)
	}
}

func (a *auth) beginRequest(s *session, key string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if s.sending || slices.Contains(s.requests, key) {
		return false
	}
	s.sending = true
	if len(s.requests) >= 128 {
		s.requests = s.requests[1:]
	}
	s.requests = append(s.requests, key)
	return true
}
func (a *auth) finishRequest(s *session) {
	a.mu.Lock()
	defer a.mu.Unlock()
	s.sending = false
}
