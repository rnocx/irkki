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
	"github.com/rnocx/irkki/internal/webbridge"
	"golang.org/x/net/websocket"
)

type Client struct {
	// noHostWindow leaves the host's own window out of what it sends.
	noHostWindow bool
	capabilities []string
	ctx          context.Context
	cancel       context.CancelFunc
	base, token  string
	http         *http.Client
	ws           *websocket.Conn
	mu           sync.Mutex
	epoch        string
	targets      map[relay.ID]Message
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
	c := &Client{noHostWindow: cfg.NoHostWindow,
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
		var refused *relay.AuthError
		var cert *tls.CertificateVerificationError
		var dns *net.DNSError
		var netErr net.Error
		switch {
		case errors.As(err, &refused):
			return nil, ErrPassword
		case errors.As(err, &cert):
			return nil, errors.New("relay TLS certificate verification failed · check the host name and trusted CA")
		case errors.As(err, &dns):
			return nil, errors.New("cannot resolve relay host · check the saved URL")
		case errors.As(err, &netErr) && netErr.Timeout():
			return nil, errors.New("relay login timed out · check network connectivity")
		case errors.As(err, &netErr):
			return nil, errors.New("cannot reach relay · check the listener, port and HTTP or HTTPS setting")
		}
		return nil, err
	}
	var auth login
	if json.Unmarshal(data, &auth) != nil || len(auth.Token) < 20 || strings.ContainsAny(auth.Token, " \r\n") {
		return nil, errors.New("invalid relay login response")
	}
	c.token = auth.Token
	c.capabilities = auth.Capabilities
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
	wc.Header.Set(pagesHeader, pagesVersion)
	wc.Header.Set(updatesHeader, updatesVersion)
	wc.Header.Set(statusHeader, statusVersion)
	if !c.noHostWindow {
		wc.Header.Set(hostHeader, hostVersion)
	}
	wc.Header.Set("Authorization", "Bearer "+c.token)
	wait, stop := context.WithTimeout(ctx, 10*time.Second)
	defer stop()
	raw, err := dial(wait, "tcp", net.JoinHostPort(u.Hostname(), port))
	if err != nil {
		return nil, hide(err)
	}
	raw = idleConn{raw}
	if u.Scheme == "wss" {
		raw = tls.Client(raw, tc)
	}
	interrupt := context.AfterFunc(wait, func() { raw.Close() })
	c.ws, err = websocket.NewClient(wc, raw)
	if !interrupt() || err != nil {
		raw.Close()
		return nil, errors.New("relay live connection failed · check WebSocket forwarding for /api/v1/live")
	}
	c.ws.MaxPayloadBytes = maxState
	context.AfterFunc(ctx, func() { raw.Close(); c.http.CloseIdleConnections() })
	success = true
	return c, nil
}

// idleTimeout is how long the live stream may stay silent. The host sends at
// least every 20 seconds.
const idleTimeout = 45 * time.Second

// idleConn times out a silent connection without cutting off a large frame that
// is still arriving over a slow link.
type idleConn struct{ net.Conn }

func (c idleConn) Read(p []byte) (int, error) {
	if err := c.SetReadDeadline(time.Now().Add(idleTimeout)); err != nil {
		return 0, err
	}
	return c.Conn.Read(p)
}

var errResponse = errors.New("invalid relay response")

// ErrUncertain reports a send or command that may have reached the server.
var ErrUncertain = errors.New("may have been sent · check before sending it again")

func refusal(body io.Reader) error {
	var f failure
	_ = json.NewDecoder(io.LimitReader(body, 1024)).Decode(&f)
	switch f.Code {
	case codeConfirm:
		return webbridge.ErrConfirm
	case codeInvalid:
		return errors.New("the relay host refused this text or command · check it")
	case codeUnknown:
		return ErrUncertain
	}
	return errors.New("relay target changed or operation refused · check the buffer and member list")
}

// uncertain rewrites a transport failure on a request that changes something.
// Only a failed dial proves the host never saw it.
func uncertain(err error) error {
	// The host accepted the request and the answer got lost.
	if errors.Is(err, errResponse) {
		return ErrUncertain
	}
	var transport *url.Error
	var op *net.OpError
	if !errors.As(err, &transport) || errors.As(err, &op) && op.Op == "dial" {
		return err
	}
	return ErrUncertain
}

func (c *Client) do(req *http.Request, status int, limit int64) ([]byte, error) {
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, hide(err)
	}
	defer res.Body.Close()
	if res.StatusCode == 401 {
		return nil, &relay.AuthError{Reason: "relay authentication failed"}
	}
	// A host that predates replies answers 204.
	older := res.StatusCode == 204 && req.Header.Get(repliesHeader) != ""
	if res.StatusCode != status && !older {
		switch res.StatusCode {
		case 413:
			if req.URL.Path == prefix+"state" {
				return nil, ErrSnapshotTooLarge
			}
		case 403:
			return nil, errors.New("relay permission denied · check /remote status")
		case 404:
			return nil, errors.New("relay endpoint unavailable · check the host version and URL")
		case 409:
			return nil, refusal(res.Body)
		case 429:
			return nil, errors.New("relay busy or rate limited · wait before retrying")
		case 400:
			return nil, errors.New("invalid relay request · check the command arguments")
		}
		return nil, errors.New("relay request refused (HTTP " + strconv.Itoa(res.StatusCode) + ")")
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || int64(len(b)) > limit {
		return nil, errResponse
	}
	return b, nil
}

func (c *Client) Close() error { c.cancel(); c.http.CloseIdleConnections(); return nil }
func (c *Client) Run(events chan<- relay.Event) {
	defer c.Close()
	if err := c.run(events); err != nil {
		select {
		case events <- relay.Event{Err: hide(err)}:
		case <-c.ctx.Done():
		}
	}
}

// ErrPassword is a refused sign-in.
var ErrPassword error = &relay.AuthError{Reason: "relay refused the password"}

// DisconnectedReason is the sign-in error of a guest the host turned away.
const DisconnectedReason = "disconnected by Irkki relay host"

func errDisconnected() error { return &relay.AuthError{Reason: DisconnectedReason} }
func (c *Client) run(events chan<- relay.Event) error {
	var last uint64
	var previous State
	for {
		var event notice
		if err := websocket.JSON.Receive(c.ws, &event); err != nil {
			if e, ok := err.(net.Error); ok && e.Timeout() {
				return errors.New("Irkki relay heartbeat timed out")
			}
			return errors.New("Irkki relay stream closed")
		}
		if event.Disconnected {
			return errDisconnected()
		}
		if event.TooLarge {
			return ErrSnapshotTooLarge
		}
		if event.Revision <= last {
			if event.Page != nil {
				return errDelta
			}
			continue
		}
		var state State
		switch {
		case event.Page != nil:
			next, err := c.livePages(event)
			if err != nil {
				return err
			}
			if next.Revision != event.Revision {
				return errDelta
			}
			state = next
		case event.Initial != nil:
			if last != 0 || event.Delta != nil {
				return errDelta
			}
			state = *event.Initial
		case event.Delta != nil:
			next, err := event.Delta.apply(previous, event.Revision)
			if err != nil {
				return err
			}
			state = next
		default:
			// Older v1 hosts only send revision notices.
			next, err := c.fetchState()
			if err != nil {
				return err
			}
			state = next
		}
		if state.Revision < event.Revision || len(state.Epoch) < 26 || len(state.Epoch) > 64 ||
			strings.Trim(state.Epoch, "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") != "" || (last != 0 && state.Epoch != previous.Epoch) {
			return errDelta
		}
		data, err := marshalDelivery(previous, state, event.Replay)
		if len(data) > maxSnapshot {
			return ErrSnapshotTooLarge
		}
		if err != nil {
			return errDelta
		}
		previous = state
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
			targets[b.Binding()] = Message{Network: b.Network, Buffer: b.ID, Target: b.Target, Close: b.Close}
		}
		c.mu.Lock()
		c.epoch = state.Epoch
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

// MarkRead uses the boundary rendered by the guest, never a newer socket update.
func (c *Client) MarkRead(id relay.ID, target uint64) error {
	c.mu.Lock()
	m := c.targets[id]
	c.mu.Unlock()
	if m.Buffer == 0 || target == 0 {
		return errDelta
	}
	return c.submit("read", operation{Network: m.Network, Buffer: m.Buffer, Target: target})
}

func (c *Client) submit(path string, m any) error {
	_, err := c.post(path, m, 204, 1024)
	return err
}
func (c *Client) post(path string, m any, status, limit int) ([]byte, error) {
	data, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	req, _ := http.NewRequestWithContext(c.ctx, "POST", c.base+path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	data, err = c.do(req, status, int64(limit))
	if err != nil && path != "whois" {
		err = uncertain(err)
	}
	return data, err
}
func (c *Client) Read(relay.ID) error { return nil } // unpositioned reads stay local
func (c *Client) Fetch(relay.ID, int) (relay.Response, error) {
	return relay.Response{}, errors.New("older relay history unavailable")
}
func (c *Client) Request(string, any) (relay.Response, error) {
	return relay.Response{}, errors.New("remote commands disabled")
}
