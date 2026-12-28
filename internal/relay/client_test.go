package relay

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

func TestCloseInterruptsStalledRelayWrite(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/version", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"relay_api_version":"0.7.0"}`))
	})
	mux.Handle("/api", websocket.Handler(func(ws *websocket.Conn) {
		var message string
		_ = websocket.Message.Receive(ws, &message)
	}))
	server := httptest.NewServer(mux)
	defer server.Close()

	blocked, peer := net.Pipe()
	defer peer.Close()
	defer blocked.Close()
	stalled := make(chan struct{}, 1)
	var dials atomic.Int32
	var pauseWrites atomic.Bool
	dialer := &net.Dialer{}
	client, err := Connect(t.Context(), Config{
		URL:        "ws" + strings.TrimPrefix(server.URL, "http") + "/api",
		AllowPlain: true,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			conn, err := dialer.DialContext(ctx, network, address)
			if err != nil {
				return nil, err
			}
			// Leave the handshake and version HTTP requests on ordinary sockets.
			if dials.Add(1) <= 2 {
				return conn, nil
			}
			return &stalledRelayConn{conn, blocked, &pauseWrites, stalled}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	pauseWrites.Store(true)
	requestDone := make(chan error, 1)
	go func() { requestDone <- client.Input(1, "hello") }()
	select {
	case <-stalled:
	case <-time.After(time.Second):
		t.Fatal("relay write did not start")
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- client.Close() }()
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("closing the relay waited for a stalled network write")
	}
	select {
	case err := <-requestDone:
		if err == nil {
			t.Fatal("pending request succeeded after close")
		}
	case <-time.After(time.Second):
		t.Fatal("closing the relay did not release its pending write")
	}
}

type stalledRelayConn struct {
	net.Conn
	blocked net.Conn
	pause   *atomic.Bool
	started chan struct{}
}

func (c *stalledRelayConn) Write(p []byte) (int, error) {
	if c.pause.Load() {
		select {
		case c.started <- struct{}{}:
		default:
		}
		return c.blocked.Write(p)
	}
	return c.Conn.Write(p)
}

func (c *stalledRelayConn) SetWriteDeadline(at time.Time) error {
	if c.pause.Load() {
		return c.blocked.SetWriteDeadline(at)
	}
	return c.Conn.SetWriteDeadline(at)
}

func (c *stalledRelayConn) Close() error {
	_ = c.blocked.Close()
	return c.Conn.Close()
}

func TestRelaySnapshotRequestsAndCorrelatedInput(t *testing.T) {
	commands := make(chan string, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/version", func(w http.ResponseWriter, r *http.Request) {
		user, pw, ok := r.BasicAuth()
		if !ok || user != "plain" || pw != "secret" {
			w.WriteHeader(401)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"relay_api_version":"2.0.0"}`))
	})
	mux.Handle("/api", websocket.Handler(func(ws *websocket.Conn) {
		defer ws.Close()
		initial, e := readInitial(ws)
		if e != nil {
			return
		}
		for _, req := range initial {
			body := json.RawMessage(`null`)
			kind := ""
			code := 204
			switch req.ID {
			case "version":
				body = json.RawMessage(`{"relay_api_version":"2.0.0"}`)
				kind = "version"
				code = 200
			case "snapshot":
				body = json.RawMessage(`[{"id":7,"name":"irc.libera.#test","short_name":"#test","local_variables":{"server":"libera","plugin":"irc","type":"channel","nick":"me"},"lines":[],"last_read_line_id":-1}]`)
				kind = "buffers"
				code = 200
			case "hotlist":
				body = json.RawMessage(`[]`)
				kind = "hotlist"
				code = 200
			}
			websocket.JSON.Send(ws, Response{Code: code, RequestID: req.ID, Type: kind, Body: body})
		}
		for {
			var req struct {
				Request string          `json:"request"`
				ID      string          `json:"request_id"`
				Body    json.RawMessage `json:"body"`
			}
			if e := websocket.JSON.Receive(ws, &req); e != nil {
				return
			}
			if req.Request == "POST /api/input" {
				var input struct {
					ID      ID     `json:"buffer_id"`
					Command string `json:"command"`
				}
				json.Unmarshal(req.Body, &input)
				commands <- input.Command
				websocket.JSON.Send(ws, Response{Code: 0, Event: "buffer_line_added", BufferID: input.ID, Type: "line", Body: json.RawMessage(`{"id":5,"displayed":true,"date":"2026-11-09T10:00:00Z","prefix":"me","message":"hello","tags":["nick_me"]}`)})
			}
			websocket.JSON.Send(ws, Response{Code: 204, RequestID: req.ID})
		}
	}))
	server := httptest.NewTLSServer(mux)
	defer server.Close()
	config := server.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	client, err := Connect(ctx, Config{URL: strings.Replace(server.URL, "https://", "wss://", 1) + "/api", Password: "secret", TLS: config})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	events := make(chan Event, 16)
	go client.Run(events)
	for i := 0; i < 4; i++ {
		select {
		case e := <-events:
			if e.Err != nil {
				t.Fatal(e.Err)
			}
		case <-ctx.Done():
			t.Fatal("initial synchronization missing")
		}
	}
	if err = client.Input(7, "hello"); err != nil {
		t.Fatal(err)
	}
	if got := <-commands; got != "hello" {
		t.Fatal(got)
	}
	select {
	case e := <-events:
		if e.Response.Event != "buffer_line_added" || e.Response.BufferID != 7 {
			t.Fatal(e)
		}
	case <-ctx.Done():
		t.Fatal("live line missing")
	}
}
func TestRelayTOTPAndPasswordRefusals(t *testing.T) {
	for _, message := range []string{"Missing TOTP", "Invalid password"} {
		t.Run(message, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/handshake" {
					w.Write([]byte(`{"totp":false,"password_hash_algo":"plain"}`))
					return
				}
				w.WriteHeader(401)
				json.NewEncoder(w).Encode(map[string]string{"error": message})
			}))
			defer server.Close()
			config := server.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
			_, err := Connect(context.Background(), Config{URL: strings.Replace(server.URL, "https://", "wss://", 1) + "/api", Password: "pw", TLS: config})
			var auth *AuthError
			if !errors.As(err, &auth) || auth.TOTP != strings.Contains(message, "TOTP") {
				t.Fatal(err)
			}
		})
	}
}
func TestRelayIDsAndPlainOptIn(t *testing.T) {
	for _, raw := range []string{"1793090232226898", "1.79309023254937e+15"} {
		var id ID
		if e := json.Unmarshal([]byte(raw), &id); e != nil || id <= 0 {
			t.Fatal(id, e)
		}
	}
	if _, err := Connect(context.Background(), Config{URL: "ws://127.0.0.1:1/api"}); err == nil {
		t.Fatal("plain relay did not require explicit TLS choice")
	}
	_ = tls.VersionTLS12
}

func TestRelayOriginRefusalIncludesHTTPStatus(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/handshake" {
			w.Write([]byte(`{"totp":false,"password_hash_algo":"plain"}`))
			return
		}
		if r.URL.Path == "/api/version" {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"relay_api_version":"2.0.0"}`))
			return
		}
		if r.Header.Get("Origin") != "irkki://app" {
			t.Error("wrong client origin")
		}
		w.WriteHeader(403)
		w.Write([]byte("origin is not allowed"))
	}))
	defer server.Close()
	config := server.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	_, err := Connect(context.Background(), Config{URL: strings.Replace(server.URL, "https://", "wss://", 1) + "/api", Password: "password-canary", TLS: config})
	if err == nil || !strings.Contains(err.Error(), "HTTP 403") || !strings.Contains(err.Error(), "websocket_allowed_origins") || strings.Contains(err.Error(), "password-canary") {
		t.Fatal(err)
	}
}

func TestHandshakeRequestsTOTPBeforeSendingCredentials(t *testing.T) {
	authenticated := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/handshake" {
			if r.Method != "POST" || r.Header.Get("Authorization") != "" || r.Header.Get("X-Weechat-Totp") != "" {
				t.Error("handshake leaked authentication")
			}
			w.Write([]byte(`{"totp":true,"password_hash_algo":"plain"}`))
			return
		}
		authenticated++
		if r.Header.Get("X-Weechat-Totp") != "123456" {
			t.Error("missing fresh TOTP")
		}
		user, password, ok := r.BasicAuth()
		if !ok || user != "plain" || password != "canary" {
			t.Error("missing authentication")
		}
		w.Write([]byte(`{"relay_api_version":"2.0.0"}`))
	}))
	defer server.Close()
	cfg := Config{Password: "canary", TLS: server.Client().Transport.(*http.Transport).TLSClientConfig.Clone()}
	u, _ := url.Parse(strings.Replace(server.URL, "https://", "wss://", 1) + "/api")
	dial := (&net.Dialer{}).DialContext
	_, _, err := probe(context.Background(), cfg, u, dial)
	var auth *AuthError
	if !errors.As(err, &auth) || !auth.TOTP || authenticated != 0 {
		t.Fatalf("unexpected challenge: %v (%d authenticated requests)", err, authenticated)
	}
	cfg.TOTP = "123456"
	if _, _, err := probe(context.Background(), cfg, u, dial); err != nil {
		t.Fatal(err)
	}
	if authenticated != 1 {
		t.Fatal("version authentication missing")
	}
}

func TestHandshakeRejectsUnsupportedAuthentication(t *testing.T) {
	for _, algorithm := range []string{`null`, `"md5"`} {
		t.Run(algorithm, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/handshake" || r.Header.Get("Authorization") != "" {
					t.Error("unexpected authenticated request")
				}
				w.Write([]byte(`{"totp":false,"password_hash_algo":` + algorithm + `}`))
			}))
			defer server.Close()
			cfg := Config{Password: "canary", TLS: server.Client().Transport.(*http.Transport).TLSClientConfig.Clone()}
			u, _ := url.Parse(strings.Replace(server.URL, "https://", "wss://", 1) + "/api")
			if _, _, err := probe(context.Background(), cfg, u, (&net.Dialer{}).DialContext); err == nil || !strings.Contains(err.Error(), "hash algorithm") {
				t.Fatal(err)
			}
		})
	}
}

func TestCorrelatedPermissionFailureStopsSession(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/version", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"relay_api_version":"2.0.0"}`)) })
	mux.Handle("/api", websocket.Handler(func(ws *websocket.Conn) {
		defer ws.Close()
		initial, e := readInitial(ws)
		if e != nil {
			return
		}
		for _, req := range initial {
			reply := Response{Code: 204, RequestID: req.ID}
			switch req.ID {
			case "snapshot":
				reply.Code, reply.Type, reply.Body = 200, "buffers", json.RawMessage(`[]`)
			case "hotlist":
				reply.Code, reply.Type, reply.Body = 200, "hotlist", json.RawMessage(`[]`)
			}
			websocket.JSON.Send(ws, reply)
		}
		var requests []request
		if websocket.JSON.Receive(ws, &requests) != nil || len(requests) != 2 {
			return
		}
		websocket.JSON.Send(ws, Response{Code: 403, RequestID: requests[0].ID})
		var extra request
		if websocket.JSON.Receive(ws, &extra) == nil {
			t.Error("permission failure triggered a fallback command")
		}
	}))
	server := httptest.NewTLSServer(mux)
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	client, err := Connect(ctx, Config{URL: strings.Replace(server.URL, "https://", "wss://", 1) + "/api", Password: "test", TLS: server.Client().Transport.(*http.Transport).TLSClientConfig.Clone()})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	events := make(chan Event, 16)
	go client.Run(events)
	for i := 0; i < 4; i++ {
		select {
		case e := <-events:
			if e.Err != nil {
				t.Fatal(e.Err)
			}
		case <-ctx.Done():
			t.Fatal("initial sync missing")
		}
	}
	// An authentication failure may cancel the pending request before it returns,
	// but the session must always emit the typed error that stops reconnection.
	_ = client.Read(1)
	select {
	case e := <-events:
		var auth *AuthError
		if !errors.As(e.Err, &auth) {
			t.Fatal("permission refusal was not classified", e.Err)
		}
	case <-ctx.Done():
		t.Fatal("missing session authentication error")
	}
}

// These test servers advertise versions that accept batched requests.
func readInitial(ws *websocket.Conn) ([]request, error) {
	var batch []request
	if err := websocket.JSON.Receive(ws, &batch); err != nil {
		return nil, err
	}
	return batch, nil
}
