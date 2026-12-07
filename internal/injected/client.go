package injected

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"golang.org/x/net/websocket"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type echoRecord struct {
	buffer        relay.ID
	sender, text  string
	action, local bool
	at            time.Time
	line          relay.Line
}
type Client struct {
	accountName            string
	discovering            map[string]bool
	apiHydrating           bool
	apiPending             []apiEvent
	historyMu              sync.Mutex
	historyPages           map[relay.ID]*historyPage
	typingMu               sync.Mutex
	typingSent             map[string]typingUpdate
	echoes                 []echoRecord
	pendingReads           map[relay.ID]int64
	ws                     *websocket.Conn
	ctx                    context.Context
	cancel                 context.CancelFunc
	done                   chan struct{}
	events                 chan relay.Event
	writeMu, pendingMu, mu sync.Mutex
	readMu                 sync.Mutex
	next                   uint64
	pending                map[uint64]chan json.RawMessage
	buffers                map[relay.ID]*buffer
	keys                   map[string]relay.ID
	servers                map[string]json.RawMessage
	nicks                  map[string]string
	lastseen               map[string]int64
	syncReady              bool
	sequence               relay.ID
	lineSequence           relay.ID
	api                    *apiClient
	apiOnly                bool
}
type buffer struct {
	memberModes    map[string]string
	wire           relay.Buffer
	server, target string
	latest         int64
	seen           map[string]relay.ID
	seenOrder      []string
}

func Connect(ctx context.Context, cfg relay.Config) (*Client, error) {
	if strings.TrimSpace(cfg.Password) == "" || strings.ContainsAny(cfg.Password, "\r\n\x00") {
		return nil, &irc.AuthError{Reason: "Enter an Injected session token, not an account password"}
	}
	address := cfg.URL
	if strings.Contains(address, "://") {
		return nil, errors.New("enter Injected host:port, normally injected-irc.com:443")
	}
	host, port, err := net.SplitHostPort(address)
	portNumber, portErr := strconv.Atoi(port)
	if err != nil || host == "" || portErr != nil || portNumber < 1 || portNumber > 65535 || strings.ContainsAny(address, "\r\n\x00%/?#") {
		return nil, errors.New("enter Injected host:port")
	}
	ip := net.ParseIP(host)
	loopback := host == "localhost" || (ip != nil && ip.IsLoopback())
	if cfg.AllowPlain && !loopback && cfg.DialContext == nil {
		return nil, errors.New("Injected tokens require TLS for remote connections; plaintext is only supported on loopback or inside SSH")
	}
	tlsConfig := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	if cfg.TLS != nil {
		tlsConfig = cfg.TLS.Clone()
		tlsConfig.InsecureSkipVerify = false
		tlsConfig.MinVersion = max(tlsConfig.MinVersion, tls.VersionTLS12)
		if tlsConfig.ServerName == "" {
			tlsConfig.ServerName = host
		}
	}
	dial := cfg.DialContext
	if dial == nil {
		dial = (&net.Dialer{Timeout: 15 * time.Second}).DialContext
	}
	scheme := "https"
	wsScheme := "wss"
	if cfg.AllowPlain {
		scheme = "http"
		wsScheme = "ws"
	}
	base := scheme + "://" + address
	transport := &http.Transport{DialContext: dial, TLSClientConfig: tlsConfig, DisableKeepAlives: true, ResponseHeaderTimeout: 15 * time.Second, MaxResponseHeaderBytes: 64 << 10}
	defer transport.CloseIdleConnections()
	httpClient := &http.Client{Transport: transport, Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, requestErr := http.NewRequestWithContext(ctx, "GET", base+"/api/servers", nil)
	if requestErr != nil || req.URL.User != nil {
		return nil, errors.New("invalid Injected endpoint")
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(cfg.Password))
	response, err := httpClient.Do(req)
	if err != nil {
		return nil, errors.New("cannot reach Injected API; check endpoint, TLS and SSH settings")
	}
	data, readErr := io.ReadAll(io.LimitReader(response.Body, (4<<20)+1))
	response.Body.Close()
	if response.StatusCode == 401 || response.StatusCode == 403 {
		return nil, &irc.AuthError{Reason: "Injected session token was rejected; sign in to Injected and replace it"}
	}
	if readErr != nil || len(data) > 4<<20 {
		return nil, errors.New("Injected server list exceeds limit or could not be read")
	}
	if response.StatusCode != 200 {
		return nil, fmt.Errorf("Injected server list returned HTTP %d", response.StatusCode)
	}
	var servers []json.RawMessage
	if json.Unmarshal(data, &servers) != nil || len(servers) > 32 {
		return nil, errors.New("Injected returned an invalid or excessive network list (maximum 32)")
	}
	accountName := ""
	meRequest, _ := http.NewRequestWithContext(ctx, "GET", base+"/api/me", nil)
	meRequest.Header.Set("Authorization", "Bearer "+strings.TrimSpace(cfg.Password))
	if meResponse, e := httpClient.Do(meRequest); e == nil {
		meData, readErr := io.ReadAll(io.LimitReader(meResponse.Body, (64<<10)+1))
		meResponse.Body.Close()
		if meResponse.StatusCode == 200 && readErr == nil && len(meData) <= 64<<10 {
			var me struct{ Username string }
			if json.Unmarshal(meData, &me) == nil && len(me.Username) <= 256 && !strings.ContainsAny(me.Username, "\r\n\x00") {
				accountName = me.Username
			}
		}
	}
	raw, err := dial(ctx, "tcp", address)
	if err != nil {
		return nil, errors.New("cannot connect to Injected WebSocket endpoint")
	}
	ok := false
	defer func() {
		if !ok {
			raw.Close()
		}
	}()
	stop := context.AfterFunc(ctx, func() { raw.Close() })
	defer stop()
	raw.SetDeadline(time.Now().Add(20 * time.Second))
	if !cfg.AllowPlain {
		secure := tls.Client(raw, tlsConfig)
		handshake, cancel := context.WithTimeout(ctx, 15*time.Second)
		err = secure.HandshakeContext(handshake)
		cancel()
		if err != nil {
			return nil, errors.New("Injected TLS verification/handshake failed")
		}
		raw = secure
	}
	wsConfig, err := websocket.NewConfig(wsScheme+"://"+address+"/socket.io/?EIO=4&transport=websocket", base)
	if err != nil {
		return nil, errors.New("invalid Injected WebSocket configuration")
	}
	ws, err := websocket.NewClient(wsConfig, raw)
	if err != nil {
		return nil, errors.New("Injected WebSocket upgrade failed")
	}
	ws.MaxPayloadBytes = 16 << 20
	text := ""
	if err = websocket.Message.Receive(ws, &text); err != nil {
		return nil, errors.New("Injected handshake was not received")
	}
	open, err := decode(text)
	if err != nil || open.kind != "open" {
		return nil, errors.New("Injected returned an invalid handshake")
	}
	tokenJSON, _ := json.Marshal(map[string]string{"token": strings.TrimSpace(cfg.Password)})
	if err = websocket.Message.Send(ws, "40"+string(tokenJSON)); err != nil {
		return nil, errors.New("Injected authentication could not be sent")
	}
	authenticated := false
	for i := 0; i < 8; i++ {
		if err = websocket.Message.Receive(ws, &text); err != nil {
			return nil, errors.New("Injected authentication connection closed")
		}
		p, e := decode(text)
		if e != nil {
			return nil, e
		}
		if p.kind == "rejected" {
			return nil, &irc.AuthError{Reason: "Injected session token was rejected; sign in again and replace it"}
		}
		if p.kind == "ping" {
			websocket.Message.Send(ws, "3"+p.data)
			continue
		}
		if p.kind == "connected" {
			authenticated = true
			break
		}
		return nil, errors.New("unexpected packet before Injected authentication")
	}
	if !authenticated {
		return nil, errors.New("Injected authentication did not complete")
	}
	run, cancel := context.WithCancel(ctx)
	c := &Client{accountName: accountName, ws: ws, ctx: run, cancel: cancel, done: make(chan struct{}), events: make(chan relay.Event, 256), pending: map[uint64]chan json.RawMessage{}, buffers: map[relay.ID]*buffer{}, keys: map[string]relay.ID{}, servers: map[string]json.RawMessage{}, nicks: map[string]string{}, lastseen: map[string]int64{}, pendingReads: map[relay.ID]int64{}, api: &apiClient{base: base, token: strings.TrimSpace(cfg.Password), httpClient: httpClient}}
	for _, config := range servers {
		var value map[string]json.RawMessage
		if json.Unmarshal(config, &value) != nil {
			continue
		}
		id := str(value, "id")
		if id == "" || len(id) > 256 {
			continue
		}
		c.servers[id] = config
		c.nicks[id] = str(value, "nickname")

	}
	for id := range c.servers {
		c.open(id, "@status")
	}
	ok = true
	raw.SetDeadline(time.Time{})
	context.AfterFunc(run, func() { ws.Close() })
	go c.readLoop(time.Duration(open.heartbeat) * time.Millisecond)
	return c, nil
}
func (c *Client) Close() error {
	if c.cancel != nil {
		c.cancel()
	}
	if c.ws != nil {
		return c.ws.Close()
	}
	return nil
}
func (c *Client) send(text string) error {
	// API-only sessions have no websocket. Reaching here means a caller used the
	// socket path anyway: fail the call, don't crash the app.
	if c.ws == nil {
		return errors.New("Injected websocket is not connected")
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	c.ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if err := websocket.Message.Send(c.ws, text); err != nil {
		return errors.New("Injected write failed")
	}
	return nil
}
func (c *Client) call(name string, value any, noArg bool) (json.RawMessage, error) {
	c.pendingMu.Lock()
	if len(c.pending) >= 64 {
		c.pendingMu.Unlock()
		return nil, errors.New("too many Injected requests pending")
	}
	c.next++
	id := c.next
	reply := make(chan json.RawMessage, 1)
	c.pending[id] = reply
	c.pendingMu.Unlock()
	defer func() { c.pendingMu.Lock(); delete(c.pending, id); c.pendingMu.Unlock() }()
	if err := c.send(event(name, value, id, noArg)); err != nil {
		return nil, err
	}
	timer := time.NewTimer(15 * time.Second)
	defer timer.Stop()
	select {
	case data := <-reply:
		var status struct {
			OK, Success *bool
			Error       json.RawMessage
		}
		json.Unmarshal(data, &status)
		if (status.OK != nil && !*status.OK) || (status.Success != nil && !*status.Success) || (len(status.Error) > 0 && string(status.Error) != "null") {
			return nil, errors.New("Injected rejected the request; check network state and permissions")
		}
		return data, nil
	case <-timer.C:
		return nil, errors.New("Injected request timed out; it was not resent")
	case <-c.ctx.Done():
		return nil, c.ctx.Err()
	case <-c.done:
		return nil, errors.New("Injected connection closed")
	}
}
func (c *Client) queue(r relay.Response) {
	select {
	case c.events <- relay.Event{Response: r}:
	case <-c.ctx.Done():
	case <-c.done:
	}
}
func (c *Client) Run(events chan<- relay.Event) {
	defer close(events)
	defer c.Close()
	if c.apiOnly {
		go c.runAPI()
	} else {
		go func() {
			if err := c.send(event("client:state", map[string]bool{"active": true}, 0, false)); err != nil {
				return
			}
			data, err := c.call("sync:get", nil, true)
			if err != nil {
				c.emitError(fmt.Errorf("Injected read synchronization failed: %w", err))
				// Keep the queued error available to Run while ending the read loop.
				c.ws.Close()
				return
			}
			c.mu.Lock()
			c.mergeRead(data)
			c.syncReady = true
			reads := c.pendingReads
			c.pendingReads = map[relay.ID]int64{}
			c.mu.Unlock()
			for id, at := range reads {
				go c.ReadAt(id, time.UnixMilli(at))
			}
		}()
	}
	forward := func(e relay.Event) bool {
		select {
		case events <- e:
			return true
		case <-c.ctx.Done():
			return false
		}
	}
	for {
		select {
		case e := <-c.events:
			if !forward(e) {
				return
			}
		case <-c.ctx.Done():
			return
		case <-c.done:
			for {
				select {
				case e := <-c.events:
					if !forward(e) {
						return
					}
				default:
					return
				}
			}
		}
	}
}
func (c *Client) readLoop(heartbeat time.Duration) {
	defer close(c.done)
	defer c.ws.Close()
	for {
		c.ws.SetReadDeadline(time.Now().Add(heartbeat))
		var text string
		err := websocket.Message.Receive(c.ws, &text)
		if err != nil {
			if c.ctx.Err() == nil {
				c.emitError(errors.New("Injected connection closed or heartbeat timed out"))
			}
			return
		}
		p, err := decode(text)
		if err != nil {
			c.emitError(err)
			return
		}
		switch p.kind {
		case "ping":
			if err := c.send("3" + p.data); err != nil {
				c.emitError(err)
				return
			}
		case "ack":
			c.pendingMu.Lock()
			reply := c.pending[p.id]
			c.pendingMu.Unlock()
			if reply != nil {
				select {
				case reply <- p.value:
				default:
				}
			}
		case "event":
			c.mu.Lock()
			c.handle(p.name, p.value)
			c.mu.Unlock()
		case "closed", "rejected":
			var e error = errors.New("Injected closed the session")
			if p.kind == "rejected" {
				e = &irc.AuthError{Reason: "Injected session expired; replace the token"}
			}
			c.emitError(e)
			return
		}
	}
}
func str(v map[string]json.RawMessage, key string) string {
	var s string
	json.Unmarshal(v[key], &s)
	return s
}
func number(v map[string]json.RawMessage, key string) int64 {
	var n int64
	json.Unmarshal(v[key], &n)
	return n
}
func wireResponse(kind string, id relay.ID, value any, eventName string) relay.Response {
	body, _ := json.Marshal(value)
	return relay.Response{Code: 200, Type: kind, BufferID: id, Body: body, Event: eventName}
}

var _ relay.Session = (*Client)(nil)

func (c *Client) emitError(err error) {
	select {
	case c.events <- relay.Event{Err: err}:
	case <-c.ctx.Done():
	}
}

func (c *Client) AccountName() string { return c.accountName }

func (c *Client) TypingAvailable() bool { return c.APIScopeAllowed("send") }
