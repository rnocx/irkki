package injected

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
)

var ErrManagedZNC = errors.New("Remove this managed ZNC network in Injected")

// Account deliberately excludes the bearer token and token ID.
type Account struct {
	Username string `json:"username"`
	Plan     string `json:"plan"`
	Token    struct {
		Name      string          `json:"name"`
		Scopes    []string        `json:"scopes"`
		ExpiresAt json.RawMessage `json:"expiresAt"`
	} `json:"token"`
}

func (a Account) Summary(now time.Time) string {
	parts := []string{a.Username}
	if a.Plan != "" {
		parts = append(parts, a.Plan+" plan")
	}
	if a.Token.Name != "" {
		parts = append(parts, "Token: "+a.Token.Name)
	}
	if a.Token.Scopes != nil {
		parts = append(parts, strings.Join(a.Token.Scopes, ", "))
	}
	if ms := millis(a.Token.ExpiresAt); ms > 0 {
		end := time.UnixMilli(ms)
		label := "Expires "
		if !end.After(now) {
			label = "Expired "
		} else if end.Sub(now) <= 7*24*time.Hour {
			label = "Expires soon: "
		}
		parts = append(parts, label+end.Format("2 Jan 2006 15:04 MST"))
	} else if string(a.Token.ExpiresAt) == "null" {
		parts = append(parts, "No expiry")
	}
	return strings.Join(parts, " · ")
}

func (c *Client) AccountSummary() string {
	if c.api == nil {
		return ""
	}
	summary := c.api.account.Summary(time.Now())
	if c.streamLive.Load() {
		summary += " · Stream connected"
	} else {
		summary += " · Stream offline"
	}
	if ms := c.lastSync.Load(); ms > 0 {
		summary += " · Last sync " + time.UnixMilli(ms).Format("2 Jan 15:04:05")
	}
	return summary
}

// CheckToken checks only /me with an explicitly entered credential. Never
// retrieve a saved token for a destination the user may still be editing.
func CheckToken(p core.Profile, token string) (string, error) {
	if strings.TrimSpace(token) == "" {
		return "", errors.New("Enter a token to test it without saving")
	}
	if p.DisableTLS {
		return "", errors.New("Enable TLS to test an Injected token")
	}
	dial, tlsConfig, err := core.Transport(p)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	api, err := authenticate(ctx, relay.Config{URL: p.Address, Password: token, TLS: tlsConfig, DialContext: dial})
	if err != nil {
		return "", err
	}
	defer api.httpClient.CloseIdleConnections()
	if api.account.Username == "" {
		return "", errors.New("Injected returned no account name")
	}
	return api.account.Summary(time.Now()), nil
}

func (n Network) Details() string {
	nick := n.State.Nickname
	if nick == "" {
		nick = n.Nickname
	} else if nick != n.Nickname && n.Nickname != "" {
		nick += " (configured " + n.Nickname + ")"
	}
	parts := []string{}
	if nick != "" {
		parts = append(parts, nick)
	}
	if n.State.Status == "connected" {
		if n.State.Modes != "" {
			parts = append(parts, n.State.Modes)
		}
		if n.State.IsOper {
			parts = append(parts, "IRC operator")
		}
		if n.State.ChannelCount == 1 {
			parts = append(parts, "1 channel")
		} else {
			parts = append(parts, fmt.Sprintf("%d channels", n.State.ChannelCount))
		}
	}
	if n.Bouncer {
		parts = append(parts, "Managed ZNC")
	}
	return strings.Join(parts, " · ")
}

// SetStartup preserves omitted fields. Commands are write-only and must
// be explicitly removed, even when the editor starts with an empty value.
func (n *Network) SetStartup(join, perform string, clear bool) {
	channels := strings.FieldsFunc(join, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' })
	if len(channels) > 0 || n.AutoJoinChannels != nil {
		n.AutoJoinChannels = append([]string{}, channels...)
	}
	n.PerformCommands = nil
	if clear {
		n.PerformCommands = []string{}
		return
	}
	for _, line := range strings.Split(perform, "\n") {
		if cmd := strings.TrimSpace(line); cmd != "" {
			n.PerformCommands = append(n.PerformCommands, cmd)
		}
	}
}

const DestinationWarning = "Changing the host or port, disabling TLS or accepting invalid certificates removes saved passwords, SASL login and startup commands unless re-entered."

func DefaultFlood() FloodProtection {
	return FloodProtection{Enabled: true, BurstCount: 4, BurstInterval: 1500}
}

func (f FloodProtection) Fields() (string, string) {
	if f == (FloodProtection{}) {
		return "", ""
	}
	return strconv.Itoa(f.BurstCount), strconv.Itoa(f.BurstInterval)
}

func ParseFlood(enabled bool, count, interval string) (FloodProtection, error) {
	count, interval = strings.TrimSpace(count), strings.TrimSpace(interval)
	if !enabled && count == "" && interval == "" {
		return FloodProtection{}, nil
	}
	n, err := strconv.Atoi(count)
	if err != nil || n < 1 {
		return FloodProtection{}, errors.New("Enter a positive whole number for the burst count")
	}
	ms, err := strconv.Atoi(interval)
	if err != nil || ms < 1 {
		return FloodProtection{}, errors.New("Enter a positive burst interval in milliseconds")
	}
	return FloodProtection{Enabled: enabled, BurstCount: n, BurstInterval: ms}, nil
}
