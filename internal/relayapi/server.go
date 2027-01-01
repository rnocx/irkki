//go:build !noweb

// Package relayapi implements Irkki's versioned terminal relay.
package relayapi

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rnocx/irkki/internal/webbridge"
	"golang.org/x/net/websocket"
)

type Config struct {
	Access
	Address, Cert, Key             string
	AllowPlain, Queries, SyncReads bool
	Verify                         func(string) bool
	// TrustProxy reads the client address a local reverse proxy reports.
	TrustProxy bool
	// OnLogin is told about each attempt, off the listener's locks.
	OnLogin func(Login)
}

type Server struct {
	trustProxy         bool
	onLogin            func(Login)
	logins             []Login
	failures           map[string]failures
	access             Access
	queries, syncReads bool
	URL                string
	epoch              string
	http               *http.Server
	ctx                context.Context
	cancel             context.CancelFunc
	source             webbridge.Session
	verify             func(string) bool
	mu                 sync.Mutex
	attempts           []time.Time
	tokens             map[string]*session
	transfers          int
	nextID             uint64
	started            time.Time
	salt               []byte // for the network IDs guests see
	// writeRate is in bytes per second.
	writeRate         int
	requests, streams chan struct{}
	loginSlot         chan struct{}
	// One certificate is read at a time, and not in quick succession.
	certBusy bool
	certAt   time.Time
}

func Start(c Config, source webbridge.Session) (*Server, error) {
	if err := c.ValidateAccess(); err != nil {
		return nil, err
	}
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
	s := &Server{started: time.Now(), salt: []byte(rand.Text()),
		epoch: rand.Text(), URL: scheme + "://" + l.Addr().String(), ctx: ctx, cancel: cancel,
		access: c.Access, queries: c.Queries, syncReads: c.SyncReads, source: source, verify: c.Verify, tokens: make(map[string]*session),
		writeRate: 128 << 10, trustProxy: c.TrustProxy, onLogin: c.OnLogin, failures: make(map[string]failures),
		requests: make(chan struct{}, 16), streams: make(chan struct{}, 16), loginSlot: make(chan struct{}, 1),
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
	session := s.tokens[token]
	s.mu.Unlock()
	if !ok || session == nil || session.ctx.Err() != nil {
		w.WriteHeader(401)
		return
	}
	// Long-lived sockets must not consume the request budget needed for
	// sends, history and HTTP snapshots.
	slots := s.requests
	live := r.Method == "GET" && path == prefix+"live"
	incremental := live && r.Header.Get(updatesHeader) == updatesVersion
	if live {
		if r.Header.Get("Origin") != origin || !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
			w.WriteHeader(426)
			return
		}
		slots = s.streams
	}
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	default:
		// A native guest logs in afresh on retry. Do not retain its unused
		// token for 12 hours when the stream limit is reached.
		if incremental {
			s.mu.Lock()
			s.releaseIdle(token, session)
			s.mu.Unlock()
		}
		w.WriteHeader(429)
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	stop := context.AfterFunc(session.ctx, cancel)
	defer stop()
	defer cancel()
	switch r.Method + " " + path {
	case "GET " + prefix + "host/status", "GET " + prefix + "host/clients", "GET " + prefix + "host/logins", "GET " + prefix + "host/list":
		s.host(ctx, session, w, r)
	case "GET " + prefix + "host/networks":
		s.networks(ctx, w, r, "")
	case "POST " + prefix + "host/connect", "POST " + prefix + "host/disconnect", "POST " + prefix + "host/reconnect", "POST " + prefix + "host/join":
		s.networks(ctx, w, r, strings.TrimPrefix(path, prefix+"host/"))
	case "POST " + prefix + "host/server-add", "POST " + prefix + "host/server-edit", "POST " + prefix + "host/server-remove":
		s.servers(ctx, w, r, strings.TrimPrefix(path, prefix+"host/server-"))
	case "POST " + prefix + "host/server-cert", "POST " + prefix + "host/server-pin", "POST " + prefix + "host/server-unpin":
		s.certificate(ctx, session, w, r, strings.TrimPrefix(path, prefix+"host/server-"))
	case "GET " + prefix + "state":
		s.serveState(ctx, session, w, r)
	case "GET " + prefix + "live":
		websocket.Handler(func(ws *websocket.Conn) {
			s.mu.Lock()
			if session.streams == 0 {
				session.since = time.Now()
			}
			session.streams++
			s.mu.Unlock()
			defer func() {
				s.mu.Lock()
				session.streams--
				if incremental {
					s.releaseIdle(token, session)
				}
				s.mu.Unlock()
			}()
			s.stream(ctx, ws, session, incremental, r.Header.Get(pagesHeader) == pagesVersion, r.Header.Get(statusHeader) == statusVersion, r.Header.Get(hostHeader) == hostVersion)
		}).ServeHTTP(w, r)
	case "POST " + prefix + "history":
		s.history(ctx, w, r)
	case "POST " + prefix + "query", "POST " + prefix + "read",
		"POST " + prefix + "join", "POST " + prefix + "part", "POST " + prefix + "nick", "POST " + prefix + "topic",
		"POST " + prefix + "whois", "POST " + prefix + "op", "POST " + prefix + "deop",
		"POST " + prefix + "voice", "POST " + prefix + "devoice", "POST " + prefix + "kick",
		"POST " + prefix + "away", "POST " + prefix + "invite", "POST " + prefix + "mode",
		"POST " + prefix + "notice", "POST " + prefix + "ban", "POST " + prefix + "unban",
		"POST " + prefix + "ctcp", "POST " + prefix + "otr", "POST " + prefix + "service", "POST " + prefix + "close":
		s.action(ctx, w, r)
	case "POST " + prefix + "send":
		var m Message
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
		d.DisallowUnknownFields()
		if d.Decode(&m) != nil || d.Decode(new(any)) != io.EOF || !m.send().Valid() {
			w.WriteHeader(400)
			return
		}
		if s.access.ReadOnly || (m.Peer != "" && !s.queries) {
			w.WriteHeader(403)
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
		b, found := s.lookup(snap, m.Network, m.Buffer)
		if err != nil || !found || (b.Private && m.Peer != "") || b.Status || b.Target != m.Target {
			refuse(w, codeStale)
			return
		}
		if err := sender.Send(ctx, m.send()); err != nil {
			refuse(w, failureCode(err))
			return
		}
		w.WriteHeader(204)
	default:
		w.WriteHeader(404)
	}
}

func refuse(w http.ResponseWriter, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(409)
	json.NewEncoder(w).Encode(failure{code})
}

// failureCode keeps backend error text on the host. Anything unrecognised may
// have happened after the write began.
func failureCode(err error) string {
	switch {
	case errors.Is(err, webbridge.ErrTarget):
		return codeStale
	case errors.Is(err, webbridge.ErrText):
		return codeInvalid
	case errors.Is(err, webbridge.ErrConfirm):
		return codeConfirm
	}
	return codeUnknown
}

// writeTime allows for a slow link: five seconds, plus the time the frame takes
// at the slowest rate we wait for.
func (s *Server) writeTime(size int) time.Time {
	return time.Now().Add(5*time.Second + time.Duration(size)*time.Second/time.Duration(s.writeRate))
}

// Bound password hashing independently of client addresses and proxy headers.
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	event := Login{At: time.Now(), Source: s.client(r), Result: "rejected"}
	// Deferred first, so it runs after the slot is free.
	defer func() { s.record(event) }()
	select {
	case s.loginSlot <- struct{}{}:
		defer func() { <-s.loginSlot }()
	default:
		event.Result = "throttled"
		w.WriteHeader(429)
		return
	}
	now := time.Now()
	if s.throttled(event.Source, now) {
		event.Result = "throttled"
		w.WriteHeader(429)
		return
	}
	user, password, ok := r.BasicAuth()
	if !ok || user != "irkki" || len(password) < 12 || len(password) > 1024 || !s.verify(password) {
		s.failed(event.Source, now)
		w.WriteHeader(401)
		return
	}
	token := rand.Text()
	s.mu.Lock()
	for k, active := range s.tokens {
		if active.ctx.Err() != nil {
			s.clearTransfer(active)
			delete(s.tokens, k)
		}
	}
	if len(s.tokens) >= 64 {
		s.mu.Unlock()
		event.Result = "full"
		w.WriteHeader(429)
		return
	}
	s.nextID++
	delete(s.failures, event.Source)
	event.Result = "signed in"
	ctx, cancel := context.WithTimeout(s.ctx, 12*time.Hour)
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	s.tokens[token] = &session{ctx: ctx, cancel: cancel, id: strconv.FormatUint(s.nextID, 10), host: host}
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(login{Token: token, Capabilities: s.capabilities()})
}

type session struct {
	ctx      context.Context
	cancel   context.CancelFunc
	id, host string
	streams  int
	since    time.Time // when the first of those streams opened
	pages    *transfer
	offer    *certOffer // the certificate last shown to this guest
}

// Caller holds s.mu.
func (s *Server) releaseIdle(token string, c *session) {
	if c.streams == 0 && s.tokens[token] == c {
		delete(s.tokens, token)
		s.clearTransfer(c)
		c.cancel()
	}
}

func (s *Server) Clients() []string {
	if !s.Running() {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var names []string
	for _, c := range s.tokens {
		if c.streams > 0 && c.ctx.Err() == nil {
			names = append(names, c.id+" "+c.host)
		}
	}
	sort.Strings(names)
	return names
}

// ClientInfo describes a connected guest. ID is what Disconnect takes.
type ClientInfo struct {
	ID, Address string
	Since       time.Time
}

// ClientDetails lists the connected guests in the order they signed in.
func (s *Server) ClientDetails() []ClientInfo {
	if !s.Running() {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var clients []ClientInfo
	for _, c := range s.tokens {
		if c.streams > 0 && c.ctx.Err() == nil {
			clients = append(clients, ClientInfo{c.id, c.host, c.since})
		}
	}
	slices.SortFunc(clients, func(x, y ClientInfo) int {
		return cmp.Or(cmp.Compare(len(x.ID), len(y.ID)), strings.Compare(x.ID, y.ID))
	})
	return clients
}

func (s *Server) Disconnect(id string) bool {
	if !s.Running() {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for token, c := range s.tokens {
		if c.id == id && c.streams > 0 && c.ctx.Err() == nil {
			delete(s.tokens, token)
			s.clearTransfer(c)
			c.cancel()
			return true
		}
	}
	return false
}

func (s *Server) stream(ctx context.Context, ws *websocket.Conn, client *session, incremental, paging, status, window bool) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// A revoked guest that has stopped reading must not hold its stream slot
	// for the length of a large write.
	stop := context.AfterFunc(ctx, func() {
		ws.SetReadDeadline(time.Now())
		ws.SetWriteDeadline(time.Now().Add(time.Second))
	})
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
	var previous State
	defer func() {
		if client.ctx.Err() == context.Canceled && s.Running() {
			ws.SetWriteDeadline(time.Now().Add(time.Second))
			_ = websocket.JSON.Send(ws, notice{Disconnected: true})
		}
	}()
	for ctx.Err() == nil {
		wait, finish := context.WithTimeout(ctx, 20*time.Second)
		revision, err := s.source.Revision(wait, last)
		finish()
		if errors.Is(err, context.DeadlineExceeded) {
			revision = last
		} else if err != nil {
			return
		}
		event := notice{Revision: revision}
		if incremental && revision > last {
			snap, err := s.source.Snapshot(ctx, last)
			if err != nil {
				return
			}
			next := s.project(forGuest(snap, window), status)
			next.Epoch = s.epoch
			event.Revision = next.Revision
			if last == 0 {
				event.Initial = &next
			} else {
				diff := changes(previous, next)
				event.Delta = &diff
				event.Replay = s.replay(ctx, previous, next)
			}
			previous = next
		}
		data, err := json.Marshal(event)
		if len(data) > maxState && len(event.Replay) > 0 {
			event.Replay = nil
			data, err = json.Marshal(event)
		}
		if err != nil || ctx.Err() != nil {
			return
		}
		ws.SetWriteDeadline(s.writeTime(len(data)))
		if len(data) > maxState {
			if !paging || !s.sendPages(ctx, ws, previous) {
				return
			}
		} else if websocket.Message.Send(ws, string(data)) != nil {
			return
		}
		last = event.Revision
		select {
		case <-ctx.Done():
			return
		case <-time.After(250 * time.Millisecond):
		}
	}
}

func (m Message) send() webbridge.Send {
	return webbridge.Send{Network: m.Network, Buffer: m.Buffer, Target: m.Target, Text: m.Text, Peer: m.Peer, Action: m.Action, Confirmed: m.Confirmed}
}

func (host *Server) project(s webbridge.Snapshot, status bool) State {
	result := State{Revision: s.Revision, Buffers: []Buffer{}}
	for _, n := range s.Networks {
		for _, b := range n.Buffers {
			if !host.visible(n, b) || b.Status && !status {
				continue
			}
			row := Buffer{Private: b.Private, Status: b.Status, Host: b.Host, HasOlder: !b.Private && b.HasOlder, Network: n.ID, Group: b.Group, ID: b.ID, Target: b.Target, Close: b.Close, Server: n.Name, Name: b.Label, Nick: b.OwnNick, Topic: b.Topic, Typing: b.Typing}
			if host.access.ReadOnly {
				row.Target, row.Close = 0, 0
			} else if host.syncReads && !b.Private {
				row.ReadTarget = b.ReadTarget
			}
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
				row.Lines = append(row.Lines, projectLine(l))
			}
			result.Buffers = append(result.Buffers, row)
		}
	}
	return result
}
