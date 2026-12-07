// Package relay implements WeeChat API v2 JSON over WebSocket, independently of
// the IRC engine and UI. Requests have bounded lifetimes and correlated replies.
package relay

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/net/websocket"
)

type ID int64

func (id *ID) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		return nil
	}
	n, e := strconv.ParseInt(string(data), 10, 64)
	if e != nil {
		f, err := strconv.ParseFloat(string(data), 64)
		if err != nil || f < 0 || f > 9_007_199_254_740_991 || f != float64(int64(f)) {
			return errors.New("invalid relay ID")
		}
		n = int64(f)
	}
	*id = ID(n)
	return nil
}
func (id ID) String() string { return strconv.FormatInt(int64(id), 10) }

type Line struct {
	ID        ID       `json:"id"`
	Date      string   `json:"date"`
	Prefix    string   `json:"prefix"`
	Message   string   `json:"message"`
	Displayed bool     `json:"displayed"`
	Highlight bool     `json:"highlight"`
	Tags      []string `json:"tags"`
}
type Nick struct {
	ID           ID `json:"id"`
	Name, Prefix string
	Visible      bool
}
type Group struct {
	ID     ID `json:"id"`
	Name   string
	Groups []Group
	Nicks  []Nick
}
type Buffer struct {
	ID        ID                `json:"id"`
	Name      string            `json:"name"`
	ShortName string            `json:"short_name"`
	Title     string            `json:"title"`
	Hidden    bool              `json:"hidden"`
	Type      string            `json:"type"`
	Local     map[string]string `json:"local_variables"`
	Lines     []Line            `json:"lines"`
	Root      Group             `json:"nicklist_root"`
	LastRead  ID                `json:"last_read_line_id"`
}
type Response struct {
	Code      int             `json:"code"`
	Message   string          `json:"message"`
	Request   string          `json:"request"`
	RequestID string          `json:"request_id"`
	Event     string          `json:"event_name"`
	BufferID  ID              `json:"buffer_id"`
	Type      string          `json:"body_type"`
	Body      json.RawMessage `json:"body"`
}
type Event struct {
	Response Response
	Err      error
}
type AuthError struct {
	TOTP   bool
	Reason string
}

func (e *AuthError) Error() string { return e.Reason }

type Config struct {
	URL, Password, TOTP, Origin string
	AllowPlain                  bool
	TLS                         *tls.Config
	DialContext                 func(context.Context, string, string) (net.Conn, error)
}
type request struct {
	Request string `json:"request"`
	ID      string `json:"request_id,omitempty"`
	Body    any    `json:"body,omitempty"`
}
type Client struct {
	ws          *websocket.Conn
	ctx         context.Context
	cancel      context.CancelFunc
	mu, writeMu sync.Mutex
	next        uint64
	pending     map[string]chan Response
	typing      atomic.Bool // relay API 0.8.0 or later: typing notifications
}

func Connect(ctx context.Context, cfg Config) (*Client, error) {
	u, err := url.Parse(cfg.URL)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "wss" && (u.Scheme != "ws" || !cfg.AllowPlain)) {
		return nil, errors.New("use wss:// with TLS enabled, or explicitly enable a plain ws:// connection")
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = "/api"
	}
	port := u.Port()
	if port == "" {
		port = "443"
		if u.Scheme == "ws" {
			port = "80"
		}
	}
	dial := cfg.DialContext
	if dial == nil {
		dial = (&net.Dialer{Timeout: 15 * time.Second}).DialContext
	}
	if err := probe(ctx, cfg, u, dial); err != nil {
		return nil, err
	}
	raw, err := dial(ctx, "tcp", net.JoinHostPort(u.Hostname(), port))
	if err != nil {
		return nil, err
	}
	if u.Scheme == "wss" {
		t := &tls.Config{ServerName: u.Hostname(), MinVersion: tls.VersionTLS12}
		if cfg.TLS != nil {
			t = cfg.TLS.Clone()
			t.InsecureSkipVerify = false
			if t.ServerName == "" {
				t.ServerName = u.Hostname()
			}
			t.MinVersion = max(t.MinVersion, tls.VersionTLS12)
		}
		secure := tls.Client(raw, t)
		handshake, cancel := context.WithTimeout(ctx, 15*time.Second)
		err = secure.HandshakeContext(handshake)
		cancel()
		if err != nil {
			raw.Close()
			return nil, err
		}
		raw = secure
	}
	origin := cfg.Origin
	if origin == "" {
		origin = "irkki://app"
	}
	config, err := websocket.NewConfig(u.String(), origin)
	if err != nil {
		raw.Close()
		return nil, err
	}
	config.Header = http.Header{"Authorization": []string{"Basic " + base64.StdEncoding.EncodeToString([]byte("plain:"+cfg.Password))}}
	if cfg.TOTP != "" {
		config.Header.Set("X-Weechat-Totp", cfg.TOTP)
	}
	raw.SetDeadline(time.Now().Add(15 * time.Second))
	stop := context.AfterFunc(ctx, func() { raw.Close() })
	upgrade := &upgradeConn{Conn: raw, capture: true}
	ws, err := websocket.NewClient(config, upgrade)
	upgrade.capture = false
	stop()
	if err != nil {
		raw.Close()
		if errors.Is(err, websocket.ErrBadStatus) {
			return nil, upgradeError(upgrade.status())
		}
		if strings.Contains(err.Error(), "401") {
			return nil, &AuthError{TOTP: true, Reason: "Relay authentication refused. Check password and enter a fresh TOTP code if enabled."}
		}
		return nil, fmt.Errorf("relay WebSocket handshake: %w", err)
	}
	upgrade.prefix = nil
	raw.SetDeadline(time.Time{})
	ws.MaxPayloadBytes = 16 << 20
	run, cancel := context.WithCancel(ctx)
	return &Client{ws: ws, ctx: run, cancel: cancel, pending: map[string]chan Response{}}, nil
}
func (c *Client) Close() error { c.cancel(); return c.ws.Close() }
func (c *Client) send(value any) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	c.ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return websocket.JSON.Send(c.ws, value)
}
func (c *Client) Request(path string, body any) (Response, error) {
	c.mu.Lock()
	if len(c.pending) >= 64 {
		c.mu.Unlock()
		return Response{}, errors.New("too many relay requests")
	}
	c.next++
	id := strconv.FormatUint(c.next, 10)
	ch := make(chan Response, 1)
	c.pending[id] = ch
	c.mu.Unlock()
	defer func() { c.mu.Lock(); delete(c.pending, id); c.mu.Unlock() }()
	if err := c.send(request{path, id, body}); err != nil {
		return Response{}, err
	}
	timer := time.NewTimer(15 * time.Second)
	defer timer.Stop()
	select {
	case <-c.ctx.Done():
		return Response{}, c.ctx.Err()
	case <-timer.C:
		return Response{}, errors.New("relay request timed out")
	case response := <-ch:
		if response.Code == 401 || response.Code == 403 {
			return response, &AuthError{Reason: "Relay authentication or permissions rejected"}
		}
		if response.Code >= 400 {
			return response, fmt.Errorf("relay returned %d for %s", response.Code, path)
		}
		return response, nil
	}
}
func (c *Client) Input(id ID, text string) error {
	if id <= 0 || text == "" || strings.ContainsAny(text, "\r\n\x00") {
		return errors.New("invalid relay input")
	}
	_, err := c.Request("POST /api/input", map[string]any{"buffer_id": id, "command": text})
	return err
}

// TypingAvailable reports whether the relay speaks API 0.8.0 or later, which
// added typing notifications. It is false until the version reply arrives.
func (c *Client) TypingAvailable() bool { return c.typing.Load() }

// Typing tells WeeChat that we are typing in a buffer: state is "active",
// "paused" or "done" (WeeChat also knows "sent", which Irkki never needs
// because the message itself ends the notification).
func (c *Client) Typing(id ID, state string) error {
	switch state {
	case "active", "paused", "done":
	default:
		return errors.New("invalid typing state")
	}
	if id <= 0 {
		return errors.New("invalid relay buffer")
	}
	if !c.TypingAvailable() {
		return nil
	}
	_, err := c.Request("POST /api/typing", map[string]any{"buffer_id": id, "state": state})
	return err
}

// supportsTyping reports whether an "x.y.z" relay API version is at least 0.8.0.
// A major version above zero is newer, so it counts.
func supportsTyping(version string) bool {
	parts := strings.SplitN(version, ".", 3)
	if len(parts) < 2 {
		return false
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	return err1 == nil && err2 == nil && (major > 0 || minor >= 8)
}

func (c *Client) Read(id ID) error {
	_, err := c.Request("POST /api/buffers/"+id.String()+"/read", nil)
	if err != nil {
		var auth *AuthError
		if errors.As(err, &auth) || c.ctx.Err() != nil {
			return err
		}
		return c.Input(id, "/buffer set hotlist -1")
	}
	return nil
}
func (c *Client) Fetch(id ID, count int) (Response, error) {
	return c.Request(fmt.Sprintf("GET /api/buffers/%s?lines=-%d&nicks=true&colors=ansi", id.String(), min(1000, max(1, count))), nil)
}
func (c *Client) Run(events chan<- Event) {
	defer close(events)
	defer c.Close()
	emit := func(e Event) bool {
		select {
		case events <- e:
			return true
		case <-c.ctx.Done():
			return false
		}
	}
	stop := context.AfterFunc(c.ctx, func() { c.ws.Close() })
	defer stop()
	initial := []request{{Request: "GET /api/version", ID: "version"}, {Request: "GET /api/buffers?lines=-100&nicks=true&colors=ansi", ID: "snapshot"}, {Request: "POST /api/sync", ID: "sync", Body: map[string]any{"colors": "ansi", "input": false, "nicks": true, "typing": true}}, {Request: "GET /api/hotlist", ID: "hotlist"}}
	if err := c.send(initial); err != nil {
		emit(Event{Err: err})
		return
	}
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-c.ctx.Done():
				return
			case <-ticker.C:
				if _, e := c.Request("POST /api/ping", nil); e != nil {
					c.ws.Close()
					return
				}
				_ = c.send(request{Request: "GET /api/hotlist", ID: "hotlist"})
			}
		}
	}()
	for {
		var response Response
		if err := websocket.JSON.Receive(c.ws, &response); err != nil {
			if c.ctx.Err() == nil {
				emit(Event{Err: err})
			}
			return
		}
		c.mu.Lock()
		pending := c.pending[response.RequestID]
		c.mu.Unlock()
		if response.Code == 401 || response.Code == 403 {
			if pending != nil {
				select {
				case pending <- response:
				default:
				}
			}
			emit(Event{Err: &AuthError{Reason: "Relay authentication or permissions rejected"}})
			return
		}
		if pending != nil {
			select {
			case pending <- response:
			default:
			}
			continue
		}
		if response.RequestID == "version" && response.Type == "version" {
			var body struct {
				Version string `json:"relay_api_version"`
			}
			if json.Unmarshal(response.Body, &body) == nil {
				c.typing.Store(supportsTyping(body.Version))
			}
		}
		if !emit(Event{Response: response}) {
			return
		}
	}
}

func probe(ctx context.Context, cfg Config, u *url.URL, dial func(context.Context, string, string) (net.Conn, error)) error {
	endpoint := *u
	if endpoint.Scheme == "wss" {
		endpoint.Scheme = "https"
	} else {
		endpoint.Scheme = "http"
	}
	endpoint.Path = strings.TrimSuffix(endpoint.Path, "/") + "/version"
	t := &tls.Config{MinVersion: tls.VersionTLS12}
	if cfg.TLS != nil {
		t = cfg.TLS.Clone()
		t.InsecureSkipVerify = false
		t.MinVersion = max(t.MinVersion, tls.VersionTLS12)
	}
	transport := &http.Transport{DialContext: dial, TLSClientConfig: t, DisableKeepAlives: true, ResponseHeaderTimeout: 15 * time.Second, MaxResponseHeaderBytes: 64 << 10}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	// The handshake is deliberately unauthenticated: discover TOTP before
	// sending the password or opening the WebSocket.
	handshake := endpoint
	handshake.Path = strings.TrimSuffix(u.Path, "/") + "/handshake"
	request, err := http.NewRequestWithContext(ctx, "POST", handshake.String(), strings.NewReader(`{"password_hash_algo":["plain"]}`))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	reply, err := client.Do(request)
	if err != nil {
		return err
	}
	data, err := io.ReadAll(io.LimitReader(reply.Body, 8193))
	reply.Body.Close()
	if err != nil {
		return err
	}
	if reply.StatusCode == http.StatusOK {
		var settings struct {
			TOTP      bool    `json:"totp"`
			Algorithm *string `json:"password_hash_algo"`
		}
		if len(data) > 8192 || json.Unmarshal(data, &settings) != nil {
			return errors.New("invalid relay handshake response")
		}
		if settings.Algorithm == nil || *settings.Algorithm != "plain" {
			return errors.New("relay requires a password hash algorithm Irkki does not yet support")
		}
		if settings.TOTP && cfg.TOTP == "" {
			return &AuthError{TOTP: true, Reason: "Relay requires a fresh TOTP code"}
		}
	} else if reply.StatusCode != http.StatusNotFound && reply.StatusCode != http.StatusMethodNotAllowed {
		return fmt.Errorf("relay handshake endpoint returned HTTP %d", reply.StatusCode)
	}
	req, e := http.NewRequestWithContext(ctx, "GET", endpoint.String(), nil)
	if e != nil {
		return e
	}
	req.SetBasicAuth("plain", cfg.Password)
	if cfg.TOTP != "" {
		req.Header.Set("X-Weechat-Totp", cfg.TOTP)
	}
	response, e := client.Do(req)
	if e != nil {
		return e
	}
	defer response.Body.Close()
	data, e = io.ReadAll(io.LimitReader(response.Body, 8193))
	if e != nil {
		return e
	}
	if len(data) > 8192 {
		return errors.New("relay version response exceeds limit")
	}
	if response.StatusCode == 401 || response.StatusCode == 403 {
		var body struct{ Error string }
		json.Unmarshal(data, &body)
		totp := strings.Contains(strings.ToUpper(body.Error), "TOTP")
		reason := "Relay rejected password or permissions"
		if totp {
			reason = "Relay requires a fresh TOTP code"
		}
		return &AuthError{TOTP: totp, Reason: reason}
	}
	if response.StatusCode != 200 {
		return fmt.Errorf("relay version endpoint returned HTTP %d", response.StatusCode)
	}
	var version struct {
		API string `json:"relay_api_version"`
	}
	if json.Unmarshal(data, &version) != nil || version.API == "" {
		return errors.New("endpoint is not a WeeChat API relay")
	}
	return nil
}
