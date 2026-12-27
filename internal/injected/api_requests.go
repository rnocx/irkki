package injected

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func networkFields(n Network) map[string]any {
	data, _ := json.Marshal(n)
	fields := map[string]any{}
	_ = json.Unmarshal(data, &fields)
	fields["username"] = n.Username
	fields["realname"] = n.Realname
	fields["saslUsername"] = n.SASLUsername
	fields["keepNick"] = n.KeepNick
	for _, key := range []string{"id", "state", "bouncer", "services", "hasPassword", "hasSaslPassword", "performCommandCount"} {
		delete(fields, key)
	}
	// A new network leaves optional settings out instead of sending them empty.
	if n.ID == "" {
		for _, key := range []string{"acceptInvalidCert", "keepNick"} {
			if fields[key] == false {
				delete(fields, key)
			}
		}
		for _, key := range []string{"name", "username", "realname", "saslUsername"} {
			if fields[key] == "" {
				delete(fields, key)
			}
		}
		if n.FloodProtection == (FloodProtection{}) {
			delete(fields, "floodProtection")
		}
	}
	// nil means the field was not returned, not that it should be cleared.
	if n.PerformCommands == nil {
		delete(fields, "performCommands")
	}
	if n.AutoJoinChannels == nil {
		delete(fields, "autoJoinChannels")
	}
	return fields
}

// APIScopeAllowed lets frontends hide actions unavailable to this token.
// Legacy sessions and older servers that omit scopes retain their behavior.
func (c *Client) APIScopeAllowed(scope string) bool {
	return c.api == nil || c.api.scopes == nil || c.api.scopes[scope]
}

func (a *apiClient) requireScope(method, path string) error {
	if path == "/api/v1/me" || a.scopes == nil {
		return nil
	}
	scope := "read"
	if method != http.MethodGet {
		scope = "send"
		if path == "/api/v1/networks" || method == http.MethodPatch || method == http.MethodDelete || strings.HasSuffix(path, "/connect") || strings.HasSuffix(path, "/disconnect") || strings.HasSuffix(path, "/reconnect") {
			scope = "manage"
		}
	}
	if !a.scopes[scope] {
		return &apiError{status: 403, code: "insufficient_scope", message: fmt.Sprintf("Injected API token needs %s access for this action", scope)}
	}
	return nil
}

func isIRCSend(method, path string) bool {
	return method != http.MethodGet && method != http.MethodDelete && !strings.HasSuffix(path, "/read-state") && !strings.HasSuffix(path, "/disconnect")
}

func waitAPI(ctx context.Context, delay time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if delay <= 0 {
		return nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// waitBackground holds a request nobody is waiting for until no other request
// is under way and the rate limit has room to spare, so what the user does
// never queues behind it.
func (a *apiClient) waitBackground(ctx context.Context) error {
	for {
		now := time.Now()
		a.mu.Lock()
		spent := a.haveWindow && now.Before(a.windowEnds) && a.remaining <= apiBackgroundReserve
		if !a.paced || a.busy == 0 && !spent && !now.Before(a.cooldown) && !now.Before(a.nextBackground) {
			if a.busy == 0 {
				gap := apiBackgroundGap
				if !a.haveWindow {
					gap = 2 * apiBackgroundGap // leave half of an unknown budget
				}
				a.nextBackground = now.Add(gap)
				a.mu.Unlock()
				return ctx.Err()
			}
		}
		// Do not wake 20 times a second during a known cooldown. Poll
		// short-lived foreground work more frequently than the rate window.
		delay := max(50*time.Millisecond, a.nextBackground.Sub(now), a.cooldown.Sub(now))
		if spent {
			delay = max(delay, min(time.Second, a.windowEnds.Sub(now)))
		}
		a.mu.Unlock()
		if err := waitAPI(ctx, delay); err != nil {
			return err
		}
	}
}

// Reserve a slot only after waiting, so cancellation never leaves a hole in
// the queue. The stream itself is long-lived and does not consume send slots.
func (a *apiClient) wait(ctx context.Context, send bool) error {
	announced := false
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		a.mu.Lock()
		deadline := a.cooldown
		// While the window has plenty left, reads go out back to back. The
		// last few requests are spaced out so a sudden burst can't strand the
		// user's own messages behind a 429.
		burst := a.paced && a.haveWindow && time.Now().Before(a.windowEnds) && a.remaining > apiBurstReserve
		if a.paced {
			deadline = later(deadline, a.requestTimes[a.requestIndex].Add(time.Minute))
			if a.nextRequest.After(deadline) && !burst {
				deadline = a.nextRequest
			}
			// Sends drain like a bucket: a few go out together, then one per
			// interval. Injected queues them for IRC the same way.
			if send {
				deadline = later(deadline, a.sendTimes[a.sendIndex].Add(time.Minute))
			}
			if allowed := a.nextSend.Add(-(apiSendBurst - 1) * apiSendInterval); send && allowed.After(deadline) {
				deadline = allowed
			}
		}
		delay := time.Until(deadline)
		if delay <= 0 {
			if a.paced {
				a.requestTimes[a.requestIndex] = time.Now()
				a.requestIndex = (a.requestIndex + 1) % len(a.requestTimes)
				if !burst {
					a.nextRequest = time.Now().Add(500 * time.Millisecond)
				}
				if a.haveWindow && a.remaining > 0 {
					a.remaining--
				}
				if send {
					a.sendTimes[a.sendIndex] = time.Now()
					a.sendIndex = (a.sendIndex + 1) % len(a.sendTimes)
					a.nextSend = later(a.nextSend, time.Now()).Add(apiSendInterval)
				}
			}
			a.mu.Unlock()
			return ctx.Err()
		}
		a.mu.Unlock()
		if send && !announced && delay >= 3*time.Second && a.delayed != nil {
			announced = true
			a.delayed(delay)
		}
		if err := waitAPI(ctx, delay); err != nil {
			return err
		}
	}
}

func retryDelay(h http.Header) time.Duration {
	if seconds, err := strconv.ParseFloat(h.Get("Retry-After"), 64); err == nil && seconds >= 0 {
		return time.Duration(seconds * float64(time.Second))
	}
	if at, err := http.ParseTime(h.Get("Retry-After")); err == nil {
		return max(0, time.Until(at))
	}
	return time.Second
}

// apiBurstReserve is how many requests of each window stay paced.
const apiBurstReserve = 20

// Background requests leave this much of each window for everything else, and
// are spaced out while there is more.
const (
	apiBackgroundReserve = 40
	apiBackgroundGap     = 500 * time.Millisecond
)

func (a *apiClient) observeLimits(r *http.Response) {
	a.observeWindow(r)
	delay := time.Duration(0)
	if r.StatusCode == http.StatusTooManyRequests {
		delay = retryDelay(r.Header)
	}
	if r.Header.Get("X-RateLimit-Remaining") == "0" {
		delay = max(delay, resetDelay(r.Header))
	}
	if delay > 0 {
		a.mu.Lock()
		if until := time.Now().Add(delay); until.After(a.cooldown) {
			a.cooldown = until
		}
		a.mu.Unlock()
	}
}

// X-RateLimit-Reset is in seconds. Also accept legacy epoch times. The
// result is capped: a misread header must never stall the client for good.
func resetDelay(h http.Header) time.Duration {
	value, err := strconv.ParseFloat(h.Get("X-RateLimit-Reset"), 64)
	if err != nil || !(value > 0) {
		return 0
	}
	var delay time.Duration
	switch {
	case value > 1e12:
		delay = time.Until(time.UnixMilli(int64(value)))
	case value > 1e9:
		delay = time.Until(time.Unix(int64(value), 0))
	default:
		delay = time.Duration(min(value, maxRateReset.Seconds()) * float64(time.Second))
	}
	return min(max(delay, 0), maxRateReset)
}

const maxRateReset = 2 * time.Minute

// observeWindow records the server's remaining budget. A response can arrive
// after later requests have already spent some of it, so within one window the
// lower number wins.
func (a *apiClient) observeWindow(r *http.Response) {
	left, err := strconv.Atoi(r.Header.Get("X-RateLimit-Remaining"))
	if err != nil || left < 0 {
		return
	}
	reset := resetDelay(r.Header)
	if reset <= 0 {
		return
	}
	now := time.Now()
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.haveWindow || now.After(a.windowEnds) {
		a.remaining = left
	} else {
		a.remaining = min(a.remaining, left)
	}
	a.windowEnds = now.Add(reset)
	a.haveWindow = true
}

// registerNetwork applies authoritative metadata without replacing buffer IDs.
func (c *Client) registerNetwork(n Network) {
	if n.ID == "" {
		return
	}
	n.Password, n.SASLPassword = "", ""
	data, _ := json.Marshal(n)
	c.mu.Lock()
	_, existed := c.servers[n.ID]
	if !existed && len(c.servers) >= 32 {
		c.mu.Unlock()
		return
	}
	c.servers[n.ID] = data
	c.generation++
	delete(c.gone, n.ID)
	nick := n.State.Nickname
	if nick == "" {
		nick = n.Nickname
	}
	c.nicks[n.ID] = nick
	c.open(n.ID, "@status")
	name := c.serverName(n.ID)
	renamed := false
	for _, b := range c.buffers {
		if b.server != n.ID {
			continue
		}
		renamed = renamed || existed && b.wire.Local["server"] != name
		b.wire.Local["nick"] = nick
		b.wire.Local["server"] = name
		b.wire.ShortName = name + " / " + b.target
		c.queue(wireResponse("buffer", b.wire.ID, c.snapshot(b), "buffer_updated"))
	}
	if renamed {
		// The buffers moved to another group, which needs their counts.
		c.hotlist()
	}
	if !existed || renamed {
		c.queue(networksChanged())
	}
	hydrate := !existed && c.syncReady
	c.mu.Unlock()
	if hydrate {
		go c.hydrateNetwork(n.ID)
	}
}

func (c *Client) discoverNetwork(server, event string, raw json.RawMessage) {
	// Called with mu held. Deduplicate events for an unknown network while the
	// metadata request is outstanding; history recovers any intervening chat.
	if c.discovering == nil {
		c.discovering = map[string]bool{}
	}
	if c.discovering[server] || server == "" || len(c.discovering) >= 32 {
		return
	}
	c.discovering[server] = true
	go func() {
		var n Network
		err := c.api.request(c.ctx, http.MethodGet, "/api/v1/networks/"+url.PathEscape(server), nil, &n)
		if err == nil && n.ID == server {
			c.registerNetwork(n)
		}
		c.mu.Lock()
		delete(c.discovering, server)
		if _, ok := c.servers[server]; ok {
			c.handle(event, raw)
		}
		c.mu.Unlock()
	}()
}

// Member privileges can coexist. Keep them all when displaying the highest
// prefix, so removing +o reveals an existing +v rather than losing it.
func (c *Client) applyMemberModes(b *buffer, changes string, params []string) {
	if b.memberModes == nil {
		b.memberModes = map[string]string{}
	}
	const modes, prefixes = "qaohv", "~&@%+"
	adding, index := true, 0
	changed := false
	for _, mode := range changes {
		if mode == '+' {
			adding = true
			continue
		}
		if mode == '-' {
			adding = false
			continue
		}
		rank := strings.IndexRune(modes, mode)
		takesParam := rank >= 0 || strings.ContainsRune("beIk", mode) || (mode == 'l' && adding)
		if !takesParam {
			continue
		}
		if index >= len(params) {
			break
		}
		nick := params[index]
		index++
		if rank < 0 {
			continue
		}
		for i := range b.wire.Root.Nicks {
			member := &b.wire.Root.Nicks[i]
			if fold(member.Name) != fold(nick) {
				continue
			}
			key := fold(nick)
			current, known := b.memberModes[key]
			if !known {
				for j, symbol := range prefixes {
					if strings.ContainsRune(member.Prefix, symbol) {
						current += string(modes[j])
					}
				}
			}
			current = strings.ReplaceAll(current, string(mode), "")
			if adding {
				current += string(mode)
			}
			b.memberModes[key] = current
			member.Prefix = ""
			for j, m := range modes {
				if strings.ContainsRune(current, m) {
					member.Prefix = string(prefixes[j])
					break
				}
			}
			changed = true
		}
	}
	if changed {
		c.queue(wireResponse("buffer", b.wire.ID, c.snapshot(b), "nicklist_changed"))
	}
}

// Smooth bursts independently of the strict rolling limit of 30 sends/minute.
const (
	apiSendInterval = 2 * time.Second
	apiSendBurst    = 4
)

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
