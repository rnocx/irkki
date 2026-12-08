package injected

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/rnocx/irkki/internal/irc"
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
	if err := c.api.request(ctx, http.MethodGet, "/api/v1/networks", nil, &response); err != nil {
		return nil, err
	}
	if len(response.Networks) > 32 {
		return nil, errors.New("Injected returned too many networks (maximum 32)")
	}
	for i := range response.Networks {
		response.Networks[i].original = networkFields(response.Networks[i])
	}
	return response.Networks, nil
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
		return fmt.Errorf("Injected network was saved but could not connect: %s", result.ConnectError)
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
	if err := c.api.request(ctx, http.MethodDelete, "/api/v1/networks/"+url.PathEscape(id), nil, nil); err != nil {
		return err
	}
	c.mu.Lock()
	delete(c.servers, id)
	delete(c.nicks, id)
	for _, b := range c.buffers {
		if b.server == id {
			c.remove(b)
		}
	}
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
	ctx                             context.Context
	base                            string
	token                           string
	httpClient                      *http.Client
	scopes                          map[string]bool
	paced                           bool
	mu                              sync.Mutex
	nextRequest, nextSend, cooldown time.Time
	// The server's own count of requests left in the current window, from the
	// X-RateLimit headers. Without it the client falls back to fixed spacing.
	remaining  int
	windowEnds time.Time
	haveWindow bool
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
	// A 429 rejects the operation before it is queued, so retrying it is safe.
	for attempt := 0; ; attempt++ {
		if err := a.wait(ctx, isIRCSend(method, path)); err != nil {
			return err
		}
		err := a.requestOnce(ctx, method, path, body, result)
		var limited *apiError
		if attempt > 0 || !errors.As(err, &limited) || limited.status != http.StatusTooManyRequests {
			return err
		}
	}
}

func (a *apiClient) requestOnce(ctx context.Context, method, path string, body any, result any) error {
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
	response, err := a.httpClient.Do(req)
	if err != nil {
		return errors.New("cannot reach Injected API; check endpoint, TLS and SSH settings")
	}
	defer response.Body.Close()
	a.observeLimits(response)
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		var failure struct {
			Error string `json:"error"`
			Code  string `json:"code"`
		}
		_ = json.NewDecoder(response.Body).Decode(&failure)
		if failure.Code == "insufficient_scope" {
			return &apiError{status: response.StatusCode, code: failure.Code, message: "Injected API token needs the required scope for this action"}
		}
		if response.StatusCode == http.StatusUnauthorized {
			return &irc.AuthError{Reason: "Injected API token is expired or revoked"}
		}
		if failure.Error != "" {
			return &apiError{status: response.StatusCode, code: failure.Code, retryAfter: retryDelay(response.Header), message: "Injected API: " + failure.Error}
		}
		return &apiError{status: response.StatusCode, code: failure.Code, retryAfter: retryDelay(response.Header), message: fmt.Sprintf("Injected API returned HTTP %d", response.StatusCode)}
	}
	if result == nil {
		return nil
	}
	if response.StatusCode == http.StatusNoContent {
		return nil
	}
	if err := json.NewDecoder(response.Body).Decode(result); err != nil {
		return errors.New("Injected returned an invalid API response")
	}
	return nil
}
