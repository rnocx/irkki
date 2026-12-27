package injected

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
)

// Service describes one of the IRC service nicknames used by Injected.
type Service struct {
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
}

type FloodProtection struct {
	Enabled       bool `json:"enabled"`
	BurstCount    int  `json:"burstCount"`
	BurstInterval int  `json:"burstInterval"`
}

// Network is the server configuration stored by Injected. The API redacts
// passwords and perform commands; original records the editable fields returned
// by the service so PATCH requests can preserve fields the user did not change.
type Network struct {
	original            map[string]any
	HasPassword         bool               `json:"hasPassword,omitempty"`
	HasSASLPassword     bool               `json:"hasSaslPassword,omitempty"`
	PerformCommandCount int                `json:"performCommandCount,omitempty"`
	ID                  string             `json:"id,omitempty"`
	Name                string             `json:"name"`
	Host                string             `json:"host"`
	Port                int                `json:"port"`
	SSL                 bool               `json:"ssl"`
	AcceptInvalidCert   bool               `json:"acceptInvalidCert"`
	Nickname            string             `json:"nickname"`
	Username            string             `json:"username,omitempty"`
	Realname            string             `json:"realname,omitempty"`
	Password            string             `json:"password,omitempty"`
	SASLUsername        string             `json:"saslUsername,omitempty"`
	SASLPassword        string             `json:"saslPassword,omitempty"`
	Bouncer             bool               `json:"bouncer,omitempty"`
	KeepNick            bool               `json:"keepNick,omitempty"`
	AutoConnect         bool               `json:"autoConnect"`
	AutoJoinChannels    []string           `json:"autoJoinChannels"`
	PerformCommands     []string           `json:"performCommands"`
	Services            map[string]Service `json:"services,omitempty"`
	FloodProtection     FloodProtection    `json:"floodProtection,omitempty"`
	State               NetworkState       `json:"state,omitempty"`
}

type NetworkState struct {
	Status       string `json:"status,omitempty"`
	Nickname     string `json:"nickname,omitempty"`
	Modes        string `json:"modes,omitempty"`
	IsOper       bool   `json:"isOper,omitempty"`
	ChannelCount int    `json:"channelCount,omitempty"`
	LastError    string `json:"lastError,omitempty"`
}

// NetworkUpdate is the body of the "network-state" and "network-removed"
// responses. A "networks-changed" response has no body: the list should be read
// again.
type NetworkUpdate struct {
	Modes        *string `json:"modes,omitempty"`
	IsOper       *bool   `json:"isOper,omitempty"`
	ChannelCount *int    `json:"channelCount,omitempty"`
	ID           string  `json:"id"`
	Status       string  `json:"status,omitempty"`
	Nickname     string  `json:"nickname,omitempty"`
	Error        string  `json:"error,omitempty"`
}

func networksChanged() relay.Response { return wireResponse("networks-changed", 0, nil, "") }

// ConnectError says Injected saved a network but could not connect it.
type ConnectError struct{ Reason string }

func (e *ConnectError) Error() string {
	return "Injected network was saved but could not connect: " + e.Reason
}

// IsScopeError reports whether the token lacks the scope a request needs.
func IsScopeError(err error) bool {
	var status *apiError
	return errors.As(err, &status) && status.code == "insufficient_scope"
}

// NetworkManager is implemented by an active Injected session. Keeping this
// interface in the backend package lets both frontends share the same API
// implementation without coupling their UI code to Client internals.
type NetworkManager interface {
	ListNetworks(context.Context) ([]Network, error)
	SaveNetwork(context.Context, Network) error
	DeleteNetwork(context.Context, string) error
	ConnectNetwork(context.Context, string) error
	DisconnectNetwork(context.Context, string) error
	ReconnectNetwork(context.Context, string) error
}

func (c *Client) ListNetworks(ctx context.Context) ([]Network, error) {
	if c.api == nil {
		return nil, errors.New("Injected network management is unavailable")
	}
	var response struct {
		Networks []Network `json:"networks"`
	}
	c.mu.Lock()
	generation := c.generation
	c.mu.Unlock()
	if err := c.api.request(ctx, http.MethodGet, "/api/v1/networks", nil, &response); err != nil {
		return nil, err
	}
	if len(response.Networks) > 32 {
		return nil, errors.New("Injected returned too many networks (maximum 32)")
	}
	for i := range response.Networks {
		response.Networks[i].original = networkFields(response.Networks[i])
	}
	c.applyNetworks(response.Networks, generation)
	return response.Networks, nil
}

// listedNetworks tells the frontend which networks the account has, so it can
// drop what it still shows for any other. The caller holds c.mu.
func (c *Client) listedNetworks() relay.Response {
	ids := slices.Sorted(maps.Keys(c.servers))
	return wireResponse("networks-listed", 0, ids, "")
}

// applyNetworks brings the session's networks and buffers in step with a list
// just read. A list requested before a later change here is left alone.
func (c *Client) applyNetworks(list []Network, generation int) {
	c.mu.Lock()
	if !c.syncReady {
		c.listSkipped = true
	}
	if !c.syncReady || generation != c.generation {
		c.mu.Unlock()
		return
	}
	listed := map[string]bool{}
	for _, network := range list {
		listed[network.ID] = true
	}
	changed := false
	for id := range c.servers {
		if !listed[id] {
			c.removeNetwork(id)
			changed = true
		}
	}
	var update []Network
	for _, network := range list {
		if raw, ok := c.servers[network.ID]; network.ID != "" && (!ok || !sameSettings(raw, network) || c.mislabelled(network.ID)) {
			// Nickname changes are the event stream's to report.
			if nick := c.nicks[network.ID]; nick != "" {
				network.State.Nickname = nick
			}
			update = append(update, network)
		}
	}
	c.mu.Unlock()
	for _, network := range update {
		c.registerNetwork(network)
	}
	if !changed && len(update) == 0 {
		return
	}
	// A new or removed name can change how networks that share one are told
	// apart.
	var stale []Network
	c.mu.Lock()
	for id, raw := range c.servers {
		var network Network
		if c.mislabelled(id) && json.Unmarshal(raw, &network) == nil {
			network.State.Nickname = c.nicks[id]
			stale = append(stale, network)
		}
	}
	c.mu.Unlock()
	for _, network := range stale {
		c.registerNetwork(network)
	}
	c.mu.Lock()
	c.queue(c.listedNetworks())
	c.queue(networksChanged())
	c.mu.Unlock()
}

// mislabelled reports whether a network's buffers carry an old name. The
// caller holds c.mu.
func (c *Client) mislabelled(id string) bool {
	b := c.buffers[c.keys[id+"\x00@status"]]
	return b != nil && b.wire.Local["server"] != c.serverName(id)
}

// sameSettings compares everything about a network but its live state.
func sameSettings(raw json.RawMessage, network Network) bool {
	var old Network
	if json.Unmarshal(raw, &old) != nil {
		return false
	}
	old.State, network.State = NetworkState{}, NetworkState{}
	network.Password, network.SASLPassword = "", ""
	a, _ := json.Marshal(old)
	b, _ := json.Marshal(network)
	return bytes.Equal(a, b)
}

// moved reports whether a connection-state event names a server address other
// than the one listed. The caller holds c.mu.
func (c *Client) moved(server string, v map[string]json.RawMessage) bool {
	var old Network
	if json.Unmarshal(c.servers[server], &old) != nil {
		return false
	}
	var port int
	var ssl bool
	host := str(v, "host")
	return host != "" && host != old.Host ||
		json.Unmarshal(v["port"], &port) == nil && port != 0 && port != old.Port ||
		len(v["ssl"]) > 0 && json.Unmarshal(v["ssl"], &ssl) == nil && ssl != old.SSL
}

// refreshNetworks reads the list again when the API has nothing better to do,
// and applies it. Requests made while one is under way share it.
func (c *Client) refreshNetworks() {
	if !c.refreshing.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer c.refreshing.Store(false)
		if c.api.waitBackground(c.ctx) != nil {
			return
		}
		if _, err := c.ListNetworks(c.ctx); err != nil && c.ctx.Err() == nil {
			core.Debugf("injected: could not refresh networks: %v", err)
		}
	}()
}

func (c *Client) SaveNetwork(ctx context.Context, network Network) error {
	if c.api == nil {
		return errors.New("Injected network management is unavailable")
	}
	if strings.TrimSpace(network.Host) == "" || network.Port < 1 || network.Port > 65535 {
		return errors.New("Injected network needs a valid host and port")
	}
	if strings.TrimSpace(network.Nickname) == "" || strings.ContainsAny(network.Nickname, " \r\n\x00:") {
		return errors.New("Injected network needs a valid nickname")
	}
	if strings.ContainsAny(network.ID, "/?#\r\n\x00") {
		return errors.New("Injected network has an invalid ID")
	}
	fields := networkFields(network)
	if network.original != nil {
		for key, value := range fields {
			if reflect.DeepEqual(value, network.original[key]) {
				delete(fields, key)
			}
		}
	}
	// Re-entering a SASL password also reaffirms its username. This matters
	// when the destination changes and Injected discards the old SASL login.
	if network.SASLPassword != "" {
		fields["saslUsername"] = network.SASLUsername
	}
	if network.ID != "" && len(fields) == 0 {
		return nil
	}
	path, method := "/api/v1/networks", http.MethodPost
	if network.ID != "" {
		path += "/" + url.PathEscape(network.ID)
		method = http.MethodPatch
	}
	var result struct {
		OK           *bool   `json:"ok"`
		Network      Network `json:"network"`
		ConnectError string  `json:"connectError"`
	}
	if err := c.api.request(ctx, method, path, fields, &result); err != nil {
		return err
	}
	if result.Network.ID != "" {
		c.registerNetwork(result.Network)
	} else if network.ID != "" {
		c.registerNetwork(network)
	}
	if result.OK != nil && !*result.OK {
		return &ConnectError{result.ConnectError}
	}
	return nil
}

func (c *Client) DeleteNetwork(ctx context.Context, id string) error {
	if c.api == nil {
		return errors.New("Injected network management is unavailable")
	}
	if strings.TrimSpace(id) == "" || strings.ContainsAny(id, "/?#\r\n\x00") {
		return errors.New("Injected network has an invalid ID")
	}
	c.mu.Lock()
	var stored Network
	_ = json.Unmarshal(c.servers[id], &stored)
	c.mu.Unlock()
	if stored.Bouncer {
		return ErrManagedZNC
	}
	if err := c.api.request(ctx, http.MethodDelete, "/api/v1/networks/"+url.PathEscape(id), nil, nil); err != nil {
		return err
	}
	c.mu.Lock()
	c.removeNetwork(id)
	c.mu.Unlock()
	return nil
}

func (c *Client) ConnectNetwork(ctx context.Context, id string) error {
	return c.networkAction(ctx, id, "connect")
}

func (c *Client) DisconnectNetwork(ctx context.Context, id string) error {
	return c.networkAction(ctx, id, "disconnect")
}

func (c *Client) ReconnectNetwork(ctx context.Context, id string) error {
	return c.networkAction(ctx, id, "reconnect")
}

func (c *Client) networkAction(ctx context.Context, id, action string) error {
	if c.api == nil {
		return errors.New("Injected network management is unavailable")
	}
	if strings.TrimSpace(id) == "" || strings.ContainsAny(id, "/?#\r\n\x00") {
		return errors.New("Injected network has an invalid ID")
	}
	return c.api.request(ctx, http.MethodPost, "/api/v1/networks/"+url.PathEscape(id)+"/"+action, nil, nil)
}

type apiClient struct {
	account                         Account
	countUnmarked                   bool
	ctx                             context.Context
	base                            string
	token                           string
	httpClient                      *http.Client
	scopes                          map[string]bool
	paced                           bool
	mu                              sync.Mutex
	nextRequest, nextSend, cooldown time.Time
	// One sliding window per API session, shared by every network.
	requestTimes [120]time.Time
	requestIndex int
	sendTimes    [30]time.Time
	sendIndex    int
	delayed      func(time.Duration)
	// The server's own count of requests left in the current window, from the
	// X-RateLimit headers. Without it the client falls back to fixed spacing.
	remaining  int
	windowEnds time.Time
	haveWindow bool
	// Requests under way, and when the next background one may start.
	busy, outstandingSends, sending int
	lastLatency                     time.Duration
	lastReply                       time.Time
	lastStatus                      int
	nextBackground                  time.Time
	// Zero means the defaults for the event stream; tests shorten them.
	retryBase, idle, listEvery time.Duration
	// wakeEvery is how often the wall clock is checked for a suspend, and now
	// reads it. Tests change both.
	wakeEvery time.Duration
	now       func() time.Time
}

// apiError keeps the HTTP status so callers can tell rejected credentials from
// temporary service failures without parsing the error message.
type apiError struct {
	status     int
	message    string
	code       string
	retryAfter time.Duration
}

func (e *apiError) Error() string { return e.message }

func (a *apiClient) request(ctx context.Context, method, path string, body any, result any) error {
	if a.ctx != nil {
		linked, cancel := context.WithCancel(ctx)
		stop := context.AfterFunc(a.ctx, cancel)
		defer stop()
		defer cancel()
		ctx = linked
		if err := a.ctx.Err(); err != nil {
			return err
		}
	}
	if err := a.requireScope(method, path); err != nil {
		return err
	}
	send := isIRCSend(method, path)
	a.mu.Lock()
	a.busy++
	if send {
		a.outstandingSends++
	}
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.busy--
		if send {
			a.outstandingSends--
		}
		a.mu.Unlock()
	}()
	// A 429 rejects the operation before it is queued, so retrying it is safe.
	for attempt := 0; ; attempt++ {
		if err := a.wait(ctx, send); err != nil {
			return err
		}
		if send {
			a.mu.Lock()
			a.sending++
			a.mu.Unlock()
		}
		err := a.requestOnce(ctx, method, path, body, result)
		if send {
			a.mu.Lock()
			a.sending--
			a.mu.Unlock()
		}
		var limited *apiError
		if attempt > 0 || !errors.As(err, &limited) || limited.status != http.StatusTooManyRequests {
			return err
		}
	}
}

// requestTimeout bounds one REST call. The event stream has no overall limit.
const requestTimeout = 30 * time.Second

func (a *apiClient) requestOnce(ctx context.Context, method, path string, body any, result any) error {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	var reader *strings.Reader
	if body == nil {
		reader = strings.NewReader("")
	} else {
		data, err := json.Marshal(body)
		if err != nil {
			return errors.New("cannot encode Injected network request")
		}
		reader = strings.NewReader(string(data))
	}
	req, err := http.NewRequestWithContext(ctx, method, a.base+path, reader)
	if err != nil {
		return errors.New("invalid Injected API request")
	}
	req.Header.Set("Authorization", "Bearer "+a.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	started := time.Now()
	response, err := a.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("cannot reach Injected API; check endpoint, TLS and SSH settings: %w", withoutURL(err))
	}
	defer response.Body.Close()
	received := time.Now()
	a.mu.Lock()
	if !received.Before(a.lastReply) {
		a.lastReply = received
		a.lastLatency = received.Sub(started)
		a.lastStatus = response.StatusCode
	}
	a.mu.Unlock()
	a.observeLimits(response)
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return responseError(response)
	}
	if result == nil {
		return nil
	}
	if response.StatusCode == http.StatusNoContent {
		return nil
	}
	if err := json.NewDecoder(response.Body).Decode(result); err != nil {
		// A write can succeed with nothing to say.
		if errors.Is(err, io.EOF) && method != http.MethodGet {
			return nil
		}
		endpoint, _, _ := strings.Cut(path, "?")
		return fmt.Errorf("Injected returned an invalid API response to %s %s: %w", method, endpoint, err)
	}
	return nil
}

// responseError turns a non-2xx response and its {error, code} body into an
// error.
func responseError(response *http.Response) error {
	var failure struct {
		Error string `json:"error"`
		Code  string `json:"code"`
	}
	_ = json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(&failure)
	result := &apiError{status: response.StatusCode, code: failure.Code, retryAfter: retryDelay(response.Header)}
	switch {
	case failure.Code == "bouncer_enabled":
		result.message = ErrManagedZNC.Error()
	case failure.Code == "plan_limit":
		result.message = "Your Injected plan has reached its network limit"
	case failure.Code == "not_connected":
		result.message = "Connect this network to IRC before sending (refused: not_connected)"
	case failure.Code == "insufficient_scope":
		result.message = "Injected API token needs the required scope for this action"
	case response.StatusCode == http.StatusUnauthorized:
		return &irc.AuthError{Reason: "Injected API token is expired or revoked"}
	case response.StatusCode >= 300 && response.StatusCode < 400:
		// Redirects are not followed, so the token only goes where the user
		// pointed it. Say where the server wanted us instead.
		result.message = fmt.Sprintf("Injected API redirected (HTTP %d) to %s; enter that host as the server address", response.StatusCode, response.Header.Get("Location"))
	case failure.Error != "":
		result.message = "Injected API: " + failure.Error
	default:
		result.message = fmt.Sprintf("Injected API returned HTTP %d", response.StatusCode)
	}
	return result
}

// withoutURL drops the request URL, which names channels and people, from a
// transport error.
func withoutURL(err error) error {
	var wrapped *url.Error
	if errors.As(err, &wrapped) {
		return wrapped.Err
	}
	return err
}
