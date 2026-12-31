// Package relay implements the WeeChat relay "api" protocol (JSON over
// WebSocket) for WeeChat 4.3 and later, independently of the IRC engine and UI.
// Requests have bounded lifetimes and correlated replies.
//
// The protocol changed shape between releases: 4.3 has no request_id and nests
// event names, 4.4 flattened them, and only 4.5 accepts several requests in one
// frame. Run and Request hide those differences.
package relay

import (
	"context"
	"crypto/tls"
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
	"unicode"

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
	NotifyLevel *int     `json:"notify_level,omitempty"`
	ID          ID       `json:"id"`
	Date        string   `json:"date"`
	Prefix      string   `json:"prefix"`
	Message     string   `json:"message"`
	Displayed   bool     `json:"displayed"`
	Highlight   bool     `json:"highlight"`
	Tags        []string `json:"tags"`
}
type Nick struct {
	Color        string `json:"color"`
	PrefixColor  string `json:"prefix_color"`
	ID           ID     `json:"id"`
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
	Modes       string            `json:"modes"`
	Number      int               `json:"number"`
	Notify      string            `json:"notify"`
	ID          ID                `json:"id"`
	Name        string            `json:"name"`
	ShortName   string            `json:"short_name"`
	Title       string            `json:"title"`
	Hidden      bool              `json:"hidden"`
	Type        string            `json:"type"`
	Local       map[string]string `json:"local_variables"`
	Lines       []Line            `json:"lines"`
	Root        Group             `json:"nicklist_root"`
	FirstUnread *bool             `json:"first_line_not_read"`
	LastRead    ID                `json:"last_read_line_id"`
}

// UnmarshalJSON marks a buffer without a read marker. WeeChat older than 4.10
// omits last_read_line_id and later versions send -1; both mean "unknown", and
// neither is a line ID (4.3 numbers its first line 0).
func (b *Buffer) UnmarshalJSON(data []byte) error {
	type plain Buffer
	aux := plain{LastRead: -1}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	*b = Buffer(aux)
	return nil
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

// UnmarshalJSON accepts every relay generation. WeeChat 4.3 nests the event as
// {"event":{"name":...,"buffer_id":...}}, later releases flatten it, and the
// buffer list arrives as body_type "buffer" before 4.4 settled on "buffers".
func (r *Response) UnmarshalJSON(data []byte) error {
	type plain Response
	var aux struct {
		plain
		Nested *struct {
			Name     string `json:"name"`
			BufferID ID     `json:"buffer_id"`
		} `json:"event"`
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	*r = Response(aux.plain)
	if aux.Nested != nil {
		if r.Event == "" {
			r.Event = aux.Nested.Name
		}
		if r.BufferID == 0 {
			r.BufferID = aux.Nested.BufferID
		}
	}
	if r.Type == "buffer" && len(r.Body) > 0 && r.Body[0] == '[' {
		r.Type = "buffers"
	}
	return nil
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
	InjectedCountUnmarked       bool
	OnDemand                    bool
	URL, Password, TOTP, Origin string
	AllowPlain                  bool
	// NoHostWindow asks an Irkki relay not to share its own Irkki window. A
	// client that doesn't keep commands typed there on the host must set it.
	NoHostWindow bool
	TLS          *tls.Config
	DialContext  func(context.Context, string, string) (net.Conn, error)
}
type request struct {
	Request string `json:"request"`
	ID      string `json:"request_id,omitempty"`
	Body    any    `json:"body,omitempty"`
}
type Client struct {
	health                              syncHealth
	verified                            atomic.Int64
	failed                              atomic.Uint64
	lastHotlist, lastRead, lastActivity atomic.Int64
	samples                             []Ping

	onDemand    bool
	ws          *websocket.Conn
	transport   net.Conn
	ctx         context.Context
	cancel      context.CancelFunc
	mu, writeMu sync.Mutex
	next        uint64
	pending     map[string]chan Response
	// 4.3 does not echo request_id. Replies still carry the request line, so
	// outstanding IDs are kept per request line and matched oldest first.
	inflight  map[string][]string
	upgrading atomic.Bool
	typing    atomic.Bool // relay API 0.7.0 or later: typing notifications
	info      serverInfo
}

// track records a request about to be sent; untrack drops it. claim names an
// unlabelled reply after the oldest outstanding request with the same line.
func (c *Client) track(line, id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.inflight == nil {
		c.inflight = map[string][]string{}
	}
	c.inflight[line] = append(c.inflight[line], id)
}
func (c *Client) untrack(line, id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	ids := c.inflight[line]
	for i, have := range ids {
		if have == id {
			ids = append(ids[:i:i], ids[i+1:]...)
			break
		}
	}
	if len(ids) == 0 {
		delete(c.inflight, line)
	} else {
		c.inflight[line] = ids
	}
}
func (c *Client) claim(r *Response) {
	if r.Request == "" {
		return
	}
	c.mu.Lock()
	ids := c.inflight[r.Request]
	if r.RequestID == "" && len(ids) > 0 {
		r.RequestID = ids[0]
	}
	c.mu.Unlock()
	if r.RequestID != "" {
		c.untrack(r.Request, r.RequestID)
	}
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
	if err := checkTOTP(cfg.TOTP); err != nil {
		return nil, err
	}
	auth, info, err := probe(ctx, cfg, u, dial)
	if err != nil {
		return nil, err
	}
	authorization, err := auth.header(cfg.Password, time.Now())
	if err != nil {
		return nil, err
	}
	raw, err := dial(ctx, "tcp", net.JoinHostPort(u.Hostname(), port))
	if err != nil {
		return nil, err
	}
	transport := raw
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
	config.Header = http.Header{"Authorization": []string{authorization}}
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
	c := &Client{onDemand: cfg.OnDemand, ws: ws, transport: transport, ctx: run, cancel: cancel, pending: map[string]chan Response{}}
	c.typing.Store(typingSupported(info.API))
	c.info = info
	return c, nil
}
func (c *Client) Close() error {
	c.cancel()
	// Closing the WebSocket writes a close frame under its writer lock.
	// Close the underlying transport to interrupt any stalled I/O immediately.
	return c.transport.Close()
}
func (c *Client) send(value any) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	c.ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return websocket.JSON.Send(c.ws, value)
}
func (c *Client) Request(path string, body any) (Response, error) {
	return c.requestFrame([]request{{Request: path, Body: body}})
}

// requestFrame waits for every reply, including errors from the first command
// of a batched read. Each request has its own ID even for identical paths.
func (c *Client) requestFrame(reqs []request) (Response, error) {
	return c.collectFrame(reqs, nil)
}

// collectFrame optionally retains individual replies for independent reads.
// A missing option in a table must not discard the rest of the batch.
func (c *Client) collectFrame(reqs []request, results []Response) (_ Response, err error) {
	defer func() {
		if err != nil {
			c.failed.Add(1)
		}
	}()
	c.mu.Lock()
	if len(c.pending)+len(reqs) > 64 {
		c.mu.Unlock()
		return Response{}, errors.New("too many relay requests")
	}
	replies := make([]chan Response, len(reqs))
	for i := range reqs {
		c.next++
		reqs[i].ID = strconv.FormatUint(c.next, 10)
		replies[i] = make(chan Response, 1)
		c.pending[reqs[i].ID] = replies[i]
	}
	c.mu.Unlock()
	for _, r := range reqs {
		c.track(r.Request, r.ID)
	}
	defer func() {
		c.mu.Lock()
		for _, r := range reqs {
			delete(c.pending, r.ID)
		}
		c.mu.Unlock()
		for _, r := range reqs {
			c.untrack(r.Request, r.ID)
		}
	}()
	var frame any = reqs
	if len(reqs) == 1 {
		frame = reqs[0]
	}
	if err := c.send(frame); err != nil {
		return Response{}, err
	}
	timer := time.NewTimer(15 * time.Second)
	defer timer.Stop()
	var response Response
	for i, ch := range replies {
		select {
		case <-c.ctx.Done():
			return Response{}, c.ctx.Err()
		case <-timer.C:
			return Response{}, errors.New("relay request timed out")
		case response = <-ch:
			if response.Code == 401 || response.Code == 403 {
				return response, &AuthError{Reason: "Relay authentication or permissions rejected"}
			}
			if results != nil {
				results[i] = response
				continue
			}
			if response.Code >= 400 {
				return response, fmt.Errorf("relay returned %d for %s", response.Code, reqs[i].Request)
			}
		}
	}
	return response, nil
}
func (c *Client) Input(id ID, text string) error {
	if c.upgrading.Load() {
		return errors.New("WeeChat is upgrading, retry after synchronization")
	}
	if id <= 0 || text == "" || strings.ContainsAny(text, "\r\n\x00") {
		return errors.New("invalid relay input")
	}
	_, err := c.Request("POST /api/input", map[string]any{"buffer_id": id, "command": text})
	return err
}

// TypingAvailable reports whether the relay supports typing notifications:
// WeeChat 5.0 (relay API 0.7.0) added POST /api/typing and the typing sync
// option. It is decided from the version before the connection opens.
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
	response, err := c.Request("POST /api/typing", map[string]any{"buffer_id": id, "state": state})
	if response.Code == 404 {
		c.typing.Store(false) // this relay has no such endpoint after all
	}
	return err
}

// typingNumber is relay_api_version_number for API 0.7.0, the first version
// with typing. WeeChat encodes major.minor.patch as one byte each.
const typingNumber = 0x0700

func typingSupported(number int) bool { return number >= typingNumber }

// apiNumber turns "0.7.0" into the 0x0700 style number older servers omit.
func apiNumber(version string) int {
	parts := strings.SplitN(version, ".", 3)
	n := 0
	for i := 0; i < 3; i++ {
		v := 0
		if i < len(parts) {
			v, _ = strconv.Atoi(parts[i])
		}
		n = n<<8 | v&0xff
	}
	return n
}

// Read advances WeeChat's last_read_line_id and removes the hotlist entry.
// These are separate operations. Submit them in one WebSocket frame on 4.5+
// to avoid a network round trip between the marker and the hotlist clear.
func (c *Client) Read(id ID) (err error) {
	defer func() {
		if err == nil {
			c.lastRead.Store(time.Now().Unix())
		}
	}()
	if id <= 0 {
		return errors.New("invalid relay buffer")
	}
	if c.upgrading.Load() {
		return errors.New("WeeChat is upgrading, retry after synchronization")
	}
	const marker = "/buffer set unread"
	const clear = "/hotlist remove"
	if c.serverInfo().API < 0x0300 {
		if err := c.Input(id, marker); err != nil {
			return err
		}
		return c.Input(id, clear)
	}
	_, err = c.requestFrame([]request{
		{Request: "POST /api/input", Body: map[string]any{"buffer_id": id, "command": marker}},
		{Request: "POST /api/input", Body: map[string]any{"buffer_id": id, "command": clear}},
	})
	return err
}
func (c *Client) Fetch(id ID, count int) (Response, error) {
	// A zero count is a nicklist refresh. Even one requested line can
	// return the entire contents of a free buffer.
	return c.Request(fmt.Sprintf("GET /api/buffers/%s?lines=%d&nicks=true&colors=ansi", id.String(), -min(1000, max(0, count))), nil)
}

// WeeChat 4.5+ accepts a request array. Taking the snapshot and subscribing
// in the same frame avoids losing events between the two operations.
func (c *Client) startSync(afterUpgrade bool) error {
	c.mu.Lock()
	c.health.begin(time.Now())
	c.mu.Unlock()
	options := map[string]any{"colors": "ansi", "input": false, "nicks": true}
	if c.TypingAvailable() {
		options["typing"] = true
	}
	if c.OptionsAvailable() {
		options["options"] = ManagedOptions
	}
	initial := []request{
		{Request: "GET /api/version", ID: "version"},
		{Request: "GET /api/buffers?lines=-100&nicks=true&colors=ansi", ID: "snapshot"},
		{Request: "POST /api/sync", ID: "sync", Body: options},
		{Request: "GET /api/hotlist", ID: "hotlist"},
	}
	if c.lazy() {
		initial[1].Request = "GET /api/buffers?lines=0&nicks=false&colors=ansi"
	}
	if afterUpgrade {
		initial = initial[1:]
	}
	for _, r := range initial {
		c.track(r.Request, r.ID)
	}
	if c.serverInfo().API >= 0x0300 {
		return c.send(initial)
	}
	for _, r := range initial {
		if err := c.send(r); err != nil {
			return err
		}
	}
	return nil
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
	stop := context.AfterFunc(c.ctx, func() { c.transport.Close() })
	defer stop()
	if err := c.startSync(false); err != nil {
		emit(Event{Err: err})
		return
	}
	go func() {
		ping := time.NewTicker(30 * time.Second)
		defer ping.Stop()
		// WeeChat has no push event for another client's hotlist removal.
		c.lastActivity.Store(time.Now().Unix())
		hotlist := time.NewTicker(5 * time.Second)
		defer hotlist.Stop()
		for {
			select {
			case <-c.ctx.Done():
				return
			case <-ping.C:
				if c.upgrading.Load() {
					continue
				}
				start := time.Now()
				if _, e := c.Request("POST /api/ping", nil); e != nil {
					c.transport.Close()
					return
				}
				c.recordPing(start)
			case now := <-hotlist.C:
				if c.upgrading.Load() {
					continue
				}
				idle := now.Unix()-c.lastActivity.Load() > 60 && now.Unix()-c.lastHotlist.Load() < 29
				c.mu.Lock()
				due, err := c.health.tick(now, idle)
				c.mu.Unlock()
				if err != nil {
					c.transport.Close()
					return
				}
				if !due {
					continue
				}
				const path = "GET /api/hotlist"
				// Keep the response in the socket reader's event order with live lines.
				if c.serverInfo().API < 0x0200 {
					c.track(path, "hotlist")
				}
				if err := c.send(request{Request: path, ID: "hotlist"}); err != nil {
					c.transport.Close()
					return
				}
			}
		}
	}()
	for {
		var response Response
		if err := websocket.JSON.Receive(c.ws, &response); err != nil {
			if c.ctx.Err() == nil {
				c.mu.Lock()
				if c.health.timeout != "" {
					err = errors.New(c.health.timeout)
				}
				c.mu.Unlock()
				emit(Event{Err: err})
			}
			return
		}
		c.claim(&response)
		if response.Type == "hotlist" && response.Code < 400 {
			c.lastHotlist.Store(time.Now().Unix())
			if len(response.Body) > 2 {
				c.lastActivity.Store(time.Now().Unix())
			}
		} else if response.Type == "line" {
			c.lastActivity.Store(time.Now().Unix())
		}
		if response.Code >= 400 && strings.HasPrefix(response.RequestID, "window:") {
			c.failed.Add(1)
		}
		switch response.Event {
		case "upgrade":
			c.upgrading.Store(true)
			_ = c.transport.SetReadDeadline(time.Now().Add(90 * time.Second))
		case "upgrade_ended":
			c.upgrading.Store(true)
			_ = c.transport.SetReadDeadline(time.Now().Add(90 * time.Second))
			c.track("GET /api/version", "upgrade-version")
			if err := c.send(request{Request: "GET /api/version", ID: "upgrade-version"}); err != nil {
				emit(Event{Err: err})
				return
			}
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
		c.mu.Lock()
		syncErr := c.health.observe(response, time.Now())
		c.mu.Unlock()
		if syncErr != nil {
			emit(Event{Err: syncErr})
			return
		}
		if c.upgrading.Load() {
			switch response.RequestID {
			case "upgrade-version", "snapshot", "sync":
				if response.Code >= 400 || response.RequestID == "snapshot" && response.Type != "buffers" {
					emit(Event{Err: fmt.Errorf("WeeChat upgrade sync failed (%d)", response.Code)})
					return
				}
				if response.RequestID == "sync" {
					_ = c.transport.SetReadDeadline(time.Time{})
					c.upgrading.Store(false)
				}
			}
		}
		if response.RequestID == "version" || response.RequestID == "upgrade-version" {
			info, ok := decodeVersion(response.Body)
			if ok {
				c.mu.Lock()
				if info.Version == "" {
					info.Version = c.info.Version
					info.WeeChat = c.info.WeeChat
				}
				c.info = info
				c.mu.Unlock()
				c.typing.Store(typingSupported(info.API))
			}
			if response.RequestID == "upgrade-version" {
				if !ok {
					emit(Event{Err: errors.New("invalid WeeChat version after upgrade")})
					return
				}
				if err := c.startSync(true); err != nil {
					emit(Event{Err: err})
					return
				}
			}
		}
		// Opening, closing or moving a buffer can renumber its neighbours.
		// Stale numbers make unrelated chats appear merged.
		switch response.Event {
		case "buffer_opened", "buffer_closed", "buffer_moved", "buffer_merged", "buffer_unmerged":
			if err := c.send(request{Request: "GET /api/buffers?lines=0&nicks=false&colors=ansi", ID: "layout"}); err != nil {
				emit(Event{Err: err})
				return
			}
		}
		// A filter change invalidates displayed flags. Request the same
		// bounded window as history, keeping replies ordered with live events.
		if response.Event == "buffer_lines_filtered" && response.BufferID > 0 {
			path := "GET /api/buffers/" + response.BufferID.String() + "?lines=-1000&colors=ansi"
			if err := c.send(request{Request: path, ID: "filters:" + response.BufferID.String()}); err != nil {
				emit(Event{Err: err})
				return
			}
		}
		if !emit(Event{Response: response}) {
			return
		}
	}
}

// serverInfo is what /api/version says about the relay, learned before the
// WebSocket opens so callers know what the server supports.
type serverInfo struct {
	API     int    // relay_api_version_number, 0x0700 for API 0.7.0
	WeeChat int    // weechat_version_number, 0x05000000 for 5.0.0
	Version string // weechat_version, "5.0.0-dev" on the development branch
}

// probe runs the unauthenticated handshake, then checks that the endpoint is a
// WeeChat API relay. It returns how to authenticate and what the server is.
func probe(ctx context.Context, cfg Config, u *url.URL, dial func(context.Context, string, string) (net.Conn, error)) (authInfo, serverInfo, error) {
	auth := plainAuth()
	allowPlain := u.Scheme == "wss" || cfg.AllowPlain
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
	offer, _ := json.Marshal(map[string]any{"password_hash_algo": offered(allowPlain)})
	request, err := http.NewRequestWithContext(ctx, "POST", handshake.String(), strings.NewReader(string(offer)))
	if err != nil {
		return auth, serverInfo{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	reply, err := client.Do(request)
	if err != nil {
		return auth, serverInfo{}, err
	}
	data, err := io.ReadAll(io.LimitReader(reply.Body, 8193))
	reply.Body.Close()
	if err != nil {
		return auth, serverInfo{}, err
	}
	if reply.StatusCode == http.StatusOK {
		var settings struct {
			TOTP       bool    `json:"totp"`
			Algorithm  *string `json:"password_hash_algo"`
			Iterations int     `json:"password_hash_iterations"`
		}
		if len(data) > 8192 || json.Unmarshal(data, &settings) != nil {
			return auth, serverInfo{}, errors.New("invalid relay handshake response")
		}
		if settings.Algorithm == nil {
			return auth, serverInfo{}, errors.New("relay requires a password hash algorithm Irkki does not support")
		}
		auth = authInfo{algorithm: *settings.Algorithm, iterations: settings.Iterations}
		if err := auth.validate(allowPlain); err != nil {
			return auth, serverInfo{}, err
		}
		// The relay checks the time baked into a hash against its own clock.
		if served, err := http.ParseTime(reply.Header.Get("Date")); err == nil {
			if skew := time.Until(served); skew > 2*time.Second || skew < -2*time.Second {
				auth.offset = skew
			}
		}
		if settings.TOTP && cfg.TOTP == "" {
			return auth, serverInfo{}, &AuthError{TOTP: true, Reason: "Relay requires a fresh TOTP code"}
		}
	} else if reply.StatusCode != http.StatusNotFound && reply.StatusCode != http.StatusMethodNotAllowed {
		return auth, serverInfo{}, fmt.Errorf("relay handshake endpoint returned HTTP %d", reply.StatusCode)
	}
	req, e := http.NewRequestWithContext(ctx, "GET", endpoint.String(), nil)
	if e != nil {
		return auth, serverInfo{}, e
	}
	authorization, e := auth.header(cfg.Password, time.Now())
	if e != nil {
		return auth, serverInfo{}, e
	}
	req.Header.Set("Authorization", authorization)
	if cfg.TOTP != "" {
		req.Header.Set("X-Weechat-Totp", cfg.TOTP)
	}
	response, e := client.Do(req)
	if e != nil {
		return auth, serverInfo{}, e
	}
	defer response.Body.Close()
	data, e = io.ReadAll(io.LimitReader(response.Body, 8193))
	if e != nil {
		return auth, serverInfo{}, e
	}
	if len(data) > 8192 {
		return auth, serverInfo{}, errors.New("relay version response exceeds limit")
	}
	if response.StatusCode == 401 || response.StatusCode == 403 {
		var body struct{ Error string }
		json.Unmarshal(data, &body)
		totp := strings.Contains(strings.ToUpper(body.Error), "TOTP")
		reason := "Relay rejected password or permissions"
		if totp {
			reason = "Relay requires a fresh TOTP code"
		}
		return auth, serverInfo{}, &AuthError{TOTP: totp, Reason: reason}
	}
	if response.StatusCode != 200 {
		return auth, serverInfo{}, fmt.Errorf("relay version endpoint returned HTTP %d", response.StatusCode)
	}
	info, ok := decodeVersion(data)
	if !ok {
		return auth, serverInfo{}, errors.New("endpoint is not a WeeChat API relay")
	}
	return auth, info, nil
}
func (c *Client) serverInfo() serverInfo { c.mu.Lock(); defer c.mu.Unlock(); return c.info }

func decodeVersion(data []byte) (serverInfo, bool) {
	var version struct {
		API     string `json:"relay_api_version"`
		Number  int    `json:"relay_api_version_number"`
		WeeChat string `json:"weechat_version"`
		Build   int    `json:"weechat_version_number"`
	}
	if json.Unmarshal(data, &version) != nil || version.API == "" {
		return serverInfo{}, false
	}
	if version.Number == 0 {
		version.Number = apiNumber(version.API)
	}
	return serverInfo{API: version.Number, WeeChat: version.Build, Version: version.WeeChat}, true
}

// nativeOTRNumber is WeeChat 5.0.0. The OTR plugin exists on the development
// branch (5.0.0-dev) and is not in any release before it.
const nativeOTRNumber = 0x05000000

// NativeOTR reports whether the relay's WeeChat can have the OTR plugin, and
// which WeeChat version it is. It says nothing about the plugin being built or
// loaded: WeeChat answers that itself when /otr runs.
func (c *Client) NativeOTR() (bool, string) {
	info := c.serverInfo()
	return info.WeeChat >= nativeOTRNumber, info.Version
}

// OTRSupport is implemented by sessions that can run WeeChat's own OTR plugin.
type OTRSupport interface{ NativeOTR() (bool, string) }

// OTRCommandError explains why a typed /otr cannot go to this relay, or returns
// nil when the line is not an /otr command or WeeChat is new enough for it.
// Irkki's own OTR handles direct IRC. On WeeChat the plugin does the work, so
// the commands are WeeChat's, not Irkki's.
func OTRCommandError(session Session, text string) error {
	name, _, _ := strings.Cut(strings.TrimSpace(text), " ")
	if !strings.EqualFold(name, "/otr") {
		return nil
	}
	if _, ok := session.(OTRBuffers); ok {
		return errors.New("OTR on Injected is run by the otr script: install it with /script, then reload scripts")
	}
	have, version := false, ""
	if s, ok := session.(OTRSupport); ok {
		have, version = s.NativeOTR()
	}
	if have {
		return nil
	}
	if version == "" {
		version = "an unknown version"
	}
	return fmt.Errorf("WeeChat's OTR plugin is only in the development branch (5.0.0-dev or newer); this relay runs WeeChat %s", version)
}

// RelayDescription is used by both network status views. Only report capabilities
// known from the handshake, never infer which plugins the server has loaded.
func (c *Client) RelayDescription() string {
	info := c.serverInfo()
	version := info.Version
	if len(version) > 64 || strings.IndexFunc(version, unicode.IsControl) >= 0 {
		version = ""
	}
	label := strings.TrimSpace("WeeChat "+version) + " · API " + fmt.Sprintf("%d.%d.%d", info.API>>16, info.API>>8&255, info.API&255)
	if c.TypingAvailable() {
		label += " · typing"
	}
	return label
}
