package relayapi

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rnocx/irkki/internal/relay"
	"golang.org/x/net/websocket"
)

type Client struct {
	ctx         context.Context
	cancel      context.CancelFunc
	base, token string
	http        *http.Client
	ws          *websocket.Conn
	mu          sync.Mutex
	targets     map[relay.ID]Message
}

func Endpoint(raw string, allowPlain bool) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Path != "" && u.Path != "/") || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("use an http:// or https:// address without credentials or a path")
	}
	if u.Scheme == "http" && strings.EqualFold(u.Hostname(), "localhost") {
		if port := u.Port(); port != "" {
			u.Host = net.JoinHostPort("127.0.0.1", port)
		} else {
			u.Host = "127.0.0.1"
		}
	}
	if u.Scheme == "http" && !allowPlain && !net.ParseIP(u.Hostname()).IsLoopback() {
		return nil, errors.New("HTTP exposes credentials and chat. Use HTTPS or explicitly add -allow-plain")
	}
	u.Path = ""
	return u, nil
}

func Connect(parent context.Context, cfg relay.Config) (*Client, error) {
	u, err := Endpoint(cfg.URL, cfg.AllowPlain)
	if err != nil {
		return nil, err
	}
	tc := &tls.Config{}
	if cfg.TLS != nil {
		tc = cfg.TLS.Clone()
	}
	if tc.InsecureSkipVerify {
		return nil, errors.New("relay requires verified TLS")
	}
	tc.MinVersion = tls.VersionTLS13
	if tc.ServerName == "" {
		tc.ServerName = u.Hostname()
	}
	dial := cfg.DialContext
	if dial == nil {
		dial = (&net.Dialer{}).DialContext
	}
	ctx, cancel := context.WithCancel(parent)
	c := &Client{
		ctx: ctx, cancel: cancel, base: u.String() + prefix,
		http: &http.Client{
			Timeout:       12 * time.Second,
			Transport:     &http.Transport{TLSClientConfig: tc, DialContext: dial, MaxResponseHeaderBytes: 16384},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
	success := false
	defer func() {
		if !success {
			c.Close()
		}
	}()
	req, err := http.NewRequestWithContext(ctx, "POST", c.base+"login", nil)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth("irkki", cfg.Password)
	data, err := c.do(req, 200, 1024)
	if err != nil {
		return nil, err
	}
	var auth login
	if json.Unmarshal(data, &auth) != nil || len(auth.Token) < 20 || strings.ContainsAny(auth.Token, " \r\n") {
		return nil, errors.New("invalid relay login response")
	}
	c.token = auth.Token
	port := u.Port()
	if u.Scheme == "https" {
		u.Scheme = "wss"
		if port == "" {
			port = "443"
		}
	} else {
		u.Scheme = "ws"
		if port == "" {
			port = "80"
		}
	}
	wc, err := websocket.NewConfig(u.String()+prefix+"live", origin)
	if err != nil {
		return nil, err
	}
	wc.Header.Set("Authorization", "Bearer "+c.token)
	wait, stop := context.WithTimeout(ctx, 10*time.Second)
	defer stop()
	raw, err := dial(wait, "tcp", net.JoinHostPort(u.Hostname(), port))
	if err != nil {
		return nil, err
	}
	if u.Scheme == "wss" {
		raw = tls.Client(raw, tc)
	}
	interrupt := context.AfterFunc(wait, func() { raw.Close() })
	c.ws, err = websocket.NewClient(wc, raw)
	if !interrupt() || err != nil {
		raw.Close()
		return nil, errors.New("relay WebSocket upgrade failed")
	}
	c.ws.MaxPayloadBytes = 1024
	context.AfterFunc(ctx, func() { raw.Close(); c.http.CloseIdleConnections() })
	success = true
	return c, nil
}

func (c *Client) do(req *http.Request, status int, limit int64) ([]byte, error) {
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == 401 {
		return nil, &relay.AuthError{Reason: "relay authentication failed"}
	}
	if res.StatusCode != status {
		return nil, errors.New("relay request refused (HTTP " + strconv.Itoa(res.StatusCode) + ")")
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || int64(len(b)) > limit {
		return nil, errors.New("invalid relay response")
	}
	return b, nil
}

func (c *Client) Close() error { c.cancel(); c.http.CloseIdleConnections(); return nil }
func (c *Client) Run(events chan<- relay.Event) {
	defer c.Close()
	if err := c.run(events); err != nil {
		select {
		case events <- relay.Event{Err: err}:
		case <-c.ctx.Done():
		}
	}
}
func (c *Client) run(events chan<- relay.Event) error {
	var last uint64
	var epoch string
	for {
		c.ws.SetReadDeadline(time.Now().Add(45 * time.Second))
		var event notice
		if err := websocket.JSON.Receive(c.ws, &event); err != nil {
			return errors.New("Irkki relay stream closed")
		}
		if event.Revision <= last {
			continue
		}
		req, _ := http.NewRequestWithContext(c.ctx, "GET", c.base+"state", nil)
		data, err := c.do(req, 200, maxState)
		if err != nil {
			return err
		}
		var state State
		if json.Unmarshal(data, &state) != nil || state.Revision < event.Revision ||
			len(state.Epoch) < 26 || len(state.Epoch) > 64 || strings.Trim(state.Epoch, "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") != "" ||
			(epoch != "" && state.Epoch != epoch) {
			return errors.New("invalid relay snapshot")
		}
		epoch = state.Epoch
		targets := make(map[relay.ID]Message)
		seen := make(map[uint64]bool)
		for _, b := range state.Buffers {
			if b.Network == 0 || b.ID == 0 || seen[b.ID] || b.Binding() <= 0 || len(b.Lines) > 100 || b.Name == "" {
				return errors.New("invalid relay buffer")
			}
			seen[b.ID] = true
			if _, ok := targets[b.Binding()]; ok {
				return errors.New("duplicate relay binding")
			}
			targets[b.Binding()] = Message{Network: b.Network, Buffer: b.ID, Target: b.Target}
		}
		c.mu.Lock()
		c.targets = targets
		c.mu.Unlock()
		last = state.Revision
		select {
		case events <- relay.Event{Response: relay.Response{Type: "irkki-state", Body: data}}:
		case <-c.ctx.Done():
			return nil
		}
	}
}

// Host-assigned target IDs change on rebind. A delayed input for an old
// binding must never be redirected to the new destination.
func (b Buffer) Binding() relay.ID {
	if b.Target != 0 {
		return relay.ID(b.Target)
	}
	return relay.ID(b.ID)
}

func (c *Client) Input(id relay.ID, text string) error {
	c.mu.Lock()
	m := c.targets[id]
	c.mu.Unlock()
	m.Text = text
	if m.Target == 0 || strings.TrimSpace(text) == "" || len(text) > 4096 || strings.HasPrefix(strings.TrimSpace(text), "/") || strings.ContainsAny(text, "\r\n\x00") {
		return errors.New("choose a writable Irkki channel and send plain text")
	}
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	req, _ := http.NewRequestWithContext(c.ctx, "POST", c.base+"send", bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	_, err = c.do(req, 204, 1024)
	return err
}
func (c *Client) Read(relay.ID) error { return nil } // local read markers only
func (c *Client) Fetch(relay.ID, int) (relay.Response, error) {
	return relay.Response{}, errors.New("older relay history unavailable")
}
func (c *Client) Request(string, any) (relay.Response, error) {
	return relay.Response{}, errors.New("remote commands disabled")
}
