//go:build !noweb

// Package relayapi implements Irkki's versioned terminal relay.
package relayapi

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/rnocx/irkki/internal/webbridge"
	"golang.org/x/net/websocket"
)

type Config struct {
	Address, Cert, Key string
	AllowPlain         bool
	Verify             func(string) bool
}

type Server struct {
	URL       string
	epoch     string
	http      *http.Server
	ctx       context.Context
	cancel    context.CancelFunc
	source    webbridge.Session
	verify    func(string) bool
	mu        sync.Mutex
	attempts  []time.Time
	tokens    map[string]time.Time
	slots     chan struct{}
	loginSlot chan struct{}
}

func Start(c Config, source webbridge.Session) (*Server, error) {
	host, _, err := net.SplitHostPort(c.Address)
	if err != nil || net.ParseIP(host) == nil || source == nil || c.Verify == nil {
		return nil, errors.New("relay requires a numeric bind address, a session and a password")
	}
	scheme := "http"
	var tc *tls.Config
	if c.Cert != "" || c.Key != "" {
		pair, err := tls.LoadX509KeyPair(c.Cert, c.Key)
		if err != nil {
			return nil, errors.New("cannot load relay certificate and key")
		}
		tc = &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{pair}}
		scheme = "https"
	} else if !net.ParseIP(host).IsLoopback() && !c.AllowPlain {
		return nil, errors.New("external HTTP requires explicit -allow-plain")
	}
	l, err := net.Listen("tcp", c.Address)
	if err != nil {
		return nil, err
	}
	if tc != nil {
		l = tls.NewListener(l, tc)
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &Server{
		epoch: rand.Text(), URL: scheme + "://" + l.Addr().String(), ctx: ctx, cancel: cancel,
		source: source, verify: c.Verify, tokens: make(map[string]time.Time),
		slots: make(chan struct{}, 16), loginSlot: make(chan struct{}, 1),
	}
	s.http = &http.Server{
		Handler: s, BaseContext: func(net.Listener) context.Context { return ctx },
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 8192,
	}
	go func() { defer cancel(); _ = s.http.Serve(l) }()
	return s, nil
}

func (s *Server) Running() bool { return s != nil && s.ctx.Err() == nil }
func (s *Server) Stop() {
	if s != nil {
		s.cancel()
		s.http.Close()
	}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	path := r.URL.Path
	if !s.Running() || r.Header.Get("Cookie") != "" || r.URL.RawQuery != "" || (r.Header.Get("Origin") != "" && (path != prefix+"live" || r.Header.Get("Origin") != origin)) {
		w.WriteHeader(403)
		return
	}
	if path == prefix+"login" && r.Method == "POST" {
		s.login(w, r)
		return
	}
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	s.mu.Lock()
	expiry := s.tokens[token]
	s.mu.Unlock()
	if !ok || !time.Now().Before(expiry) {
		w.WriteHeader(401)
		return
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		w.WriteHeader(429)
		return
	}
	ctx, cancel := context.WithDeadline(r.Context(), expiry)
	defer cancel()
	switch r.Method + " " + path {
	case "GET " + prefix + "state":
		snap, err := s.source.Snapshot(ctx, 0)
		if err != nil {
			w.WriteHeader(503)
			return
		}
		state := project(snap)
		state.Epoch = s.epoch
		data, err := json.Marshal(state)
		if err != nil || len(data) > maxState {
			w.WriteHeader(503)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(data)
	case "GET " + prefix + "live":
		if r.Header.Get("Origin") != origin || !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
			w.WriteHeader(426)
			return
		}
		websocket.Handler(func(ws *websocket.Conn) { s.stream(ctx, ws) }).ServeHTTP(w, r)
	case "POST " + prefix + "send":
		var m Message
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
		d.DisallowUnknownFields()
		if d.Decode(&m) != nil || d.Decode(new(any)) != io.EOF || !m.send().Valid() {
			w.WriteHeader(400)
			return
		}
		sender, ok := s.source.(webbridge.Sender)
		if !ok {
			w.WriteHeader(403)
			return
		}
		ctx, stop := context.WithTimeout(ctx, 8*time.Second)
		defer stop()
		snap, err := s.source.View(ctx, m.Network, m.Buffer, 1)
		b, found := snap.Lookup(m.Network, m.Buffer)
		if err != nil || !found || b.Private || b.Target != m.Target {
			w.WriteHeader(409)
			return
		}
		if err := sender.Send(ctx, m.send()); err != nil {
			w.WriteHeader(409)
			return
		}
		w.WriteHeader(204)
	default:
		w.WriteHeader(404)
	}
}

// Bound password hashing independently of client addresses and proxy headers.
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	select {
	case s.loginSlot <- struct{}{}:
		defer func() { <-s.loginSlot }()
	default:
		w.WriteHeader(429)
		return
	}
	now := time.Now()
	for len(s.attempts) > 0 && now.Sub(s.attempts[0]) >= time.Minute {
		s.attempts = s.attempts[1:]
	}
	if len(s.attempts) >= 10 {
		w.WriteHeader(429)
		return
	}
	user, password, ok := r.BasicAuth()
	if !ok || user != "irkki" || len(password) < 12 || len(password) > 1024 || !s.verify(password) {
		s.attempts = append(s.attempts, now)
		w.WriteHeader(401)
		return
	}
	token := rand.Text()
	s.mu.Lock()
	for k, end := range s.tokens {
		if !now.Before(end) {
			delete(s.tokens, k)
		}
	}
	if len(s.tokens) >= 64 {
		s.mu.Unlock()
		w.WriteHeader(429)
		return
	}
	s.tokens[token] = now.Add(12 * time.Hour)
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(login{Token: token})
}

func (s *Server) stream(ctx context.Context, ws *websocket.Conn) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { ws.SetDeadline(time.Now()) })
	defer stop()
	ws.SetDeadline(time.Time{})
	ws.MaxPayloadBytes = 128
	// Receive only to detect client closure. The live feed is one-way.
	go func() {
		defer cancel()
		var unexpected string
		_ = websocket.Message.Receive(ws, &unexpected)
	}()
	var last uint64
	for ctx.Err() == nil {
		wait, finish := context.WithTimeout(ctx, 20*time.Second)
		revision, err := s.source.Revision(wait, last)
		finish()
		if errors.Is(err, context.DeadlineExceeded) {
			revision = last
		} else if err != nil {
			return
		}
		ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if websocket.JSON.Send(ws, notice{Revision: revision}) != nil {
			return
		}
		last = revision
		select {
		case <-ctx.Done():
			return
		case <-time.After(250 * time.Millisecond):
		}
	}
}

func (m Message) send() webbridge.Send {
	return webbridge.Send{Network: m.Network, Buffer: m.Buffer, Target: m.Target, Text: m.Text}
}

func project(s webbridge.Snapshot) State {
	result := State{Revision: s.Revision, Buffers: []Buffer{}}
	for _, n := range s.Networks {
		for _, b := range n.Buffers {
			if b.Private {
				continue
			}
			row := Buffer{Network: n.ID, Group: b.Group, ID: b.ID, Target: b.Target, Server: n.Name, Name: b.Label, Nick: b.OwnNick, Topic: b.Topic}
			for _, m := range b.Members {
				row.Members = append(row.Members, Member{Nick: m.Nick, Prefix: m.Prefix})
			}
			if b.Server != "" {
				row.Server = b.Server
			}
			if row.Name == "" {
				row.Name = b.Name
			}
			for _, l := range b.Lines {
				row.Lines = append(row.Lines, Line{At: l.At, Text: l.Text, Highlight: l.Highlight, Unread: l.Unread, Mode: l.Mode, Membership: l.Membership})
			}
			result.Buffers = append(result.Buffers, row)
		}
	}
	return result
}
