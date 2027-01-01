package injected

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/rnocx/irkki/internal/certpin"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/relay"
)

func authenticate(ctx context.Context, cfg relay.Config) (*apiClient, error) {
	if strings.TrimSpace(cfg.Password) == "" || strings.ContainsAny(cfg.Password, "\r\n\x00") {
		return nil, &irc.AuthError{Reason: "Enter an Injected API token"}
	}
	address, err := NormalizeAddress(cfg.URL, cfg.AllowPlain)
	if err != nil {
		return nil, err
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return nil, errors.New("enter Injected host:port")
	}
	scheme := "https"
	if cfg.AllowPlain {
		scheme = "http"
	}
	tlsConfig := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	if cfg.TLS != nil {
		tlsConfig = cfg.TLS.Clone()
		certpin.Harden(tlsConfig)
		tlsConfig.MinVersion = max(tlsConfig.MinVersion, tls.VersionTLS12)
		if tlsConfig.ServerName == "" {
			tlsConfig.ServerName = host
		}
	}
	transport := &http.Transport{TLSClientConfig: tlsConfig, DialContext: cfg.DialContext, TLSHandshakeTimeout: 15 * time.Second, ResponseHeaderTimeout: requestTimeout}
	httpClient := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	api := &apiClient{base: scheme + "://" + address, token: strings.TrimSpace(cfg.Password), httpClient: httpClient, paced: true}
	me := &api.account
	if err := api.request(ctx, http.MethodGet, "/api/v1/me", nil, me); err != nil {
		var status *apiError
		if errors.As(err, &status) && (status.status == http.StatusUnauthorized || status.status == http.StatusForbidden) {
			return nil, &irc.AuthError{Reason: "Injected API token was rejected; check that it is valid and has read access"}
		}
		return nil, err
	}
	if me.Token.Scopes != nil {
		api.scopes = map[string]bool{}
		for _, scope := range me.Token.Scopes {
			api.scopes[scope] = true
		}
		if !api.scopes["read"] {
			return nil, &irc.AuthError{Reason: "Injected API token needs read access"}
		}
	}

	return api, nil
}

// ConnectAPI validates the token before loading any networks.
func ConnectAPI(ctx context.Context, cfg relay.Config) (*Client, error) {
	api, err := authenticate(ctx, cfg)
	if err != nil {
		return nil, err
	}
	api.countUnmarked = cfg.InjectedCountUnmarked
	var response struct {
		Networks []Network `json:"networks"`
	}
	if err := api.request(ctx, http.MethodGet, "/api/v1/networks", nil, &response); err != nil {
		return nil, err
	}
	if len(response.Networks) > 32 {
		return nil, errors.New("Injected returned too many networks (maximum 32)")
	}
	run, cancel := context.WithCancel(ctx)
	api.ctx = run
	c := &Client{
		accountName: api.account.Username, api: api, ctx: run, cancel: cancel,
		done: make(chan struct{}), events: make(chan relay.Event, 256),
		buffers: map[relay.ID]*buffer{},
		keys:    map[string]relay.ID{}, servers: map[string]json.RawMessage{}, nicks: map[string]string{},
		lastseen: map[string]int64{},
	}
	api.delayed = func(delay time.Duration) {
		c.queue(wireResponse("injected-delay", 0, fmt.Sprintf("Injected rate limit · sending delayed by at least %s", delay.Round(time.Second)), ""))
	}
	for _, network := range response.Networks {
		if network.ID == "" {
			continue
		}
		data, _ := json.Marshal(network)
		c.servers[network.ID] = data
		nick := network.State.Nickname
		if nick == "" {
			nick = network.Nickname
		}
		c.nicks[network.ID] = nick
		c.open(network.ID, "@status")
	}
	// Know who is protected before the first event arrives, so a message or a
	// rename never has to wait on the worker to be handled correctly.
	for _, network := range response.Networks {
		if nick := c.nicks[network.ID]; nick == "" {
			continue
		} else if st, err := c.otrFor(network.ID, nick); err == nil {
			st.load()
		}
	}
	return c, nil
}

func (c *Client) hydrateAPI() bool {
	c.mu.Lock()
	c.queue(c.listedNetworks())
	servers := make([]string, 0, len(c.servers))
	for server := range c.servers {
		servers = append(servers, server)
	}
	c.mu.Unlock()
	// Networks are independent, so a few load side by side. The pacer still
	// holds the total to the server's budget.
	var failed atomic.Bool
	forEachParallel(c.ctx, apiNetworkWorkers, servers, func(server string) {
		if !c.hydrateNetwork(server) {
			failed.Store(true)
		}
	})
	c.finishSync()
	// A list asked for while history was loading is read again, so it does not
	// wait for the next periodic read.
	c.mu.Lock()
	skipped := c.listSkipped
	c.listSkipped = false
	c.mu.Unlock()
	if skipped {
		go func() {
			if _, err := c.ListNetworks(c.ctx); err != nil && c.ctx.Err() == nil {
				core.Debugf("injected: could not refresh networks: %v", err)
			}
		}()
	}
	return !failed.Load()
}

func (c *Client) hydrateNetwork(server string) bool {
	c.mu.Lock()
	if c.readPending == nil {
		c.readPending = map[string]bool{}
	}
	c.readPending[server] = true
	c.mu.Unlock()
	ok := c.apiReadState(server)
	if !ok && c.ctx.Err() == nil {
		_ = waitAPI(c.ctx, time.Second)
		ok = c.apiReadState(server)
	}
	var incomplete atomic.Bool
	incomplete.Store(!ok)
	c.mu.Lock()
	raw, exists := c.servers[server]
	var network Network
	_ = json.Unmarshal(raw, &network)
	if exists {
		c.handle("irc:event:connection-state", mustJSON(map[string]any{"serverId": server, "status": network.State.Status, "nickname": network.State.Nickname}))
	}
	c.mu.Unlock()
	if !exists {
		return true
	}
	// Buffers open first, so the sidebar fills after two requests. History
	// then loads for the status buffer and queries before channels, a few at a
	// time. Member lists come last: the nicklist only matters once a channel is
	// on screen, and channels-sync already carries them when a network connects.
	var channels struct {
		Channels json.RawMessage `json:"channels"`
	}
	var buffers struct {
		Channels []string `json:"channels"`
		Queries  []string `json:"queries"`
	}
	base := "/api/v1/networks/" + url.PathEscape(server)
	var lists sync.WaitGroup
	lists.Add(2)
	failed := func(what string, err error) {
		var status *apiError
		if c.ctx.Err() != nil || errors.As(err, &status) && status.code == "not_connected" {
			return
		}
		c.mu.Lock()
		incomplete.Store(true)
		c.notice(server, "Injected: could not load "+what+": "+err.Error())
		c.mu.Unlock()
	}
	go func() {
		defer lists.Done()
		if err := c.api.request(c.ctx, http.MethodGet, base+"/channels", nil, &channels); err != nil {
			channels.Channels = nil
			failed("channels", err)
		}
	}()
	go func() {
		defer lists.Done()
		if err := c.api.request(c.ctx, http.MethodGet, base+"/buffers", nil, &buffers); err != nil {
			buffers.Queries = nil
			failed("conversations", err)
		}
	}()
	lists.Wait()
	joined, _ := namedList(channels.Channels)
	opened := make([]relay.ID, 0, len(joined)+1)
	for _, channel := range append([]namedEntry{{name: "@status"}}, joined...) {
		if id, ok := c.apiOpen(server, channel); ok {
			opened = append(opened, id)
		}
	}
	// Every conversation is listed now, after two requests. Unread counts are
	// measured against the read markers above as each history arrives: the
	// status buffer and channels here, private conversations in the background.
	queries := c.listQueries(server, buffers.Queries)
	forEachParallel(c.ctx, apiHydrationWorkers, opened, func(id relay.ID) {
		if response, err := c.apiHistory(id, 100); err == nil {
			c.queue(response)
		} else {
			failed("history", err)
		}
		c.apiBackfillUnread(id, nil)
	})
	lazy := make([]lazyHistory, len(queries))
	for i, id := range queries {
		lazy[i] = lazyHistory{id: id}
	}
	c.enqueueHistory(lazy...)
	names := make([]string, 0, len(joined))
	for _, channel := range joined {
		names = append(names, channel.name)
	}
	forEachParallel(c.ctx, apiHydrationWorkers, names, func(name string) {
		if retryable(c.apiMembers(server, name)) {
			incomplete.Store(true)
		}
	})
	return !incomplete.Load()
}

// apiBackfillUnread pages further back when the first 100 messages are all
// newer than the read marker, so a busy channel shows its real unread count
// instead of stopping at the size of the first page. pause, when set, is
// called before each further page and may give up.
func (c *Client) apiBackfillUnread(id relay.ID, pause func() bool) {
	for range 4 {
		c.mu.Lock()
		b := c.buffers[id]
		if b == nil || len(b.wire.Lines) == 0 || len(b.wire.Lines) >= historyLimit {
			c.mu.Unlock()
			return
		}
		marker := c.lastseen[b.server+":"+strings.ToLower(b.target)]
		oldest, _ := time.Parse(time.RFC3339Nano, b.wire.Lines[0].Date)
		before := len(b.wire.Lines)
		c.mu.Unlock()
		if marker == 0 || oldest.UnixMilli() <= marker {
			return
		}
		if pause != nil && !pause() {
			return
		}
		response, err := c.apiHistoryPage(id, 500, true)
		if err != nil {
			return
		}
		c.queue(response)
		c.mu.Lock()
		grew := c.buffers[id] == b && len(b.wire.Lines) > before
		c.mu.Unlock()
		if !grew {
			return
		}
	}
}

// apiHydrationWorkers bounds concurrent startup requests. The pacer still
// holds them to the server's budget; this only keeps the connection count low.
const apiHydrationWorkers = 4

// apiNetworkWorkers is how many networks hydrate at the same time.
const apiNetworkWorkers = 3

// forEachParallel runs fn over items with at most n in flight, starting them in
// order so earlier items are favoured.
func forEachParallel[T any](ctx context.Context, n int, items []T, fn func(T)) {
	var wg sync.WaitGroup
	slots := make(chan struct{}, n)
	for _, item := range items {
		if ctx.Err() != nil {
			break
		}
		slots <- struct{}{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			fn(item)
		}()
	}
	wg.Wait()
}

// apiReadState loads the account's read markers. Until it succeeds, unread
// counts for the network stay at zero instead of guessing from history.
func (c *Client) apiReadState(server string) bool {
	var result struct {
		ReadState []map[string]json.RawMessage `json:"readState"`
	}
	path := "/api/v1/networks/" + url.PathEscape(server) + "/read-state"
	if err := c.api.request(c.ctx, http.MethodGet, path, nil, &result); err != nil {
		// The network still opens; history and live messages work without
		// markers, they just aren't counted as unread.
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, marker := range result.ReadState {
		target := str(marker, "target")
		if target == "" {
			continue
		}
		if isTimeString(marker["lastReadTimestamp"]) {
			c.stringTimes.Store(true)
		}
		key := server + ":" + strings.ToLower(target)
		c.lastseen[key] = max(c.lastseen[key], number(marker, "lastReadTimestamp"))
	}
	// A successful reconnect can recover from a failed initial marker request.
	delete(c.readPending, server)
	c.hotlist()
	return true
}

func (c *Client) apiReadAt(id relay.ID, at time.Time) error {
	c.readMu.Lock()
	defer c.readMu.Unlock()
	c.mu.Lock()
	b := c.buffers[id]
	if b == nil {
		c.mu.Unlock()
		return nil
	}
	boundary := b.latest
	if !at.IsZero() {
		boundary = min(boundary, at.UnixMilli())
	}
	server, target := b.server, b.target
	key := server + ":" + strings.ToLower(target)
	if boundary <= c.lastseen[key] {
		c.mu.Unlock()
		return nil
	}
	if !c.APIScopeAllowed("send") {
		c.lastseen[key] = boundary
		c.hotlist()
		c.mu.Unlock()
		return nil
	}
	c.mu.Unlock()

	body := map[string]any{"target": target, "lastReadTimestamp": boundary}
	if c.stringTimes.Load() {
		body["lastReadTimestamp"] = time.UnixMilli(boundary).UTC().Format("2006-01-02T15:04:05.000Z07:00")
	}
	path := "/api/v1/networks/" + url.PathEscape(server) + "/read-state"
	var result struct {
		LastReadTimestamp json.RawMessage `json:"lastReadTimestamp"`
	}
	// This PUT is monotonic. Retry a transient failure once with the exact
	// displayed boundary, never the latest message at retry time.
	for attempt := 0; ; attempt++ {
		err := c.api.request(c.ctx, http.MethodPut, path, body, &result)
		if err == nil {
			break
		}
		var status *apiError
		if attempt > 0 || !retryable(err) || errors.As(err, &status) && status.status == http.StatusTooManyRequests || waitAPI(c.ctx, time.Second) != nil {
			return err
		}
		c.mu.Lock()
		obsolete := c.buffers[id] != b || c.lastseen[key] >= boundary
		c.mu.Unlock()
		if obsolete {
			return nil
		}
		result.LastReadTimestamp = nil
	}
	c.mu.Lock()
	// The write was accepted, so remember it even if the reply omits the value.
	accepted := millis(result.LastReadTimestamp)
	if accepted <= 0 {
		accepted = boundary
	}
	// A concurrent SSE update may already have advanced beyond this reply.
	c.lastseen[key] = max(c.lastseen[key], accepted)
	c.hotlist()
	c.mu.Unlock()
	return nil
}

// apiOpen creates the buffer without loading its history.
func (c *Client) apiOpen(server string, channel namedEntry) (relay.ID, bool) {
	target := channel.name
	if strings.TrimSpace(target) == "" {
		return 0, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	b := c.open(server, target)
	if b == nil {
		return 0, false
	}
	if channel.fields != nil {
		b.channelInfo(channel.fields)
		c.queue(wireResponse("buffer", b.wire.ID, c.snapshot(b), "buffer_updated"))
	}
	return b.wire.ID, true
}

func (c *Client) apiMembers(server, channel string) error {
	var result struct {
		Members json.RawMessage `json:"members"`
	}
	path := "/api/v1/networks/" + url.PathEscape(server) + "/members?channel=" + url.QueryEscape(channel)
	if err := c.api.request(c.ctx, http.MethodGet, path, nil, &result); err != nil {
		return err
	}
	members, ok := memberList(result.Members)
	if !ok {
		return errors.New("invalid Injected member list")
	}
	c.mu.Lock()
	if b := c.buffers[c.keys[server+"\x00"+fold(channel)]]; b != nil {
		c.setMembers(b, members)
	}
	c.mu.Unlock()
	return nil
}

func mustJSON(value any) json.RawMessage {
	data, _ := json.Marshal(value)
	return data
}

type typingUpdate struct {
	at    time.Time
	state string
}

type historyPage struct {
	mu        sync.Mutex // one request per buffer at a time; buffers load in parallel
	buffer    *buffer
	cursor    string
	loaded    bool
	exhausted bool
}

func (c *Client) apiHistory(id relay.ID, count int) (relay.Response, error) {
	return c.apiHistoryPage(id, count, false)
}

func (c *Client) apiHistoryPage(id relay.ID, count int, older bool) (relay.Response, error) {
	c.mu.Lock()
	b := c.buffers[id]
	if b == nil {
		c.mu.Unlock()
		return relay.Response{}, errors.New("Injected buffer no longer exists")
	}
	server, target := b.server, b.target
	c.mu.Unlock()
	c.historyMu.Lock()
	if c.historyPages == nil {
		c.historyPages = map[relay.ID]*historyPage{}
	}
	page := c.historyPages[id]
	if page == nil || page.buffer != b {
		page = &historyPage{buffer: b}
		c.historyPages[id] = page
	}
	c.historyMu.Unlock()
	page.mu.Lock()
	defer page.mu.Unlock()
	c.mu.Lock()
	if c.buffers[id] != b {
		c.mu.Unlock()
		return relay.Response{}, errors.New("Injected buffer no longer exists")
	}
	if older && (len(b.wire.Lines) >= historyLimit || page.loaded && page.exhausted) {
		snapshot := c.snapshot(b)
		c.mu.Unlock()
		return wireResponse("buffer", id, snapshot, ""), nil
	}
	c.mu.Unlock()
	before := ""
	if older && page.loaded {
		before = page.cursor
	}
	messages, cursor, err := c.fetchHistory(server, target, count, before)
	if err != nil {
		return relay.Response{}, err
	}
	if !page.loaded || older {
		page.loaded = true
		page.exhausted = cursor == ""
		if cursor != "" {
			page.cursor = cursor
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.buffers[id] != b {
		return relay.Response{}, errors.New("Injected buffer no longer exists")
	}
	occurrences := motdOccurrences{}
	var newest int64
	for _, message := range messages {
		c.mergeLine(b, message, true, occurrences)
		newest = max(newest, number(message, "timestamp"))
	}
	c.sortLines(b)
	if !c.api.countUnmarked && b.floor == 0 && c.lastseen[server+":"+strings.ToLower(target)] == 0 {
		b.floor = newest
	}
	c.hotlist()
	return wireResponse("buffer", id, c.snapshot(b), ""), nil
}

func (c *Client) apiSend(path string, body map[string]any) error {
	for _, field := range body {
		if value, ok := field.(string); ok && (!utf8.ValidString(value) || strings.ContainsAny(value, "\r\n\x00")) {
			return errors.New("Injected requires valid UTF-8 without line breaks or NUL")
		}
	}
	if strings.HasSuffix(path, "/raw") {
		line, _ := body["line"].(string)
		if strings.TrimSpace(line) == "" || len(line) > 510 {
			return errors.New("Injected raw lines must contain 1 to 510 UTF-8 bytes")
		}
	}
	if strings.HasSuffix(path, "/messages") {
		if text, _ := body["text"].(string); text == "" || len(text) > messageBytes {
			return fmt.Errorf("Injected messages may contain at most %d UTF-8 bytes", messageBytes)
		}
	}
	return c.api.request(c.ctx, http.MethodPost, path, body, nil)
}

func (c *Client) apiTyping(server, target, state string) error {
	if !c.APIScopeAllowed("send") {
		return nil
	}
	// Typing shares the 30/minute IRC limit. Drop frequent updates rather than
	// queueing stale indicators ahead of chat messages.
	c.typingMu.Lock()
	defer c.typingMu.Unlock()
	if c.typingSent == nil {
		c.typingSent = map[string]typingUpdate{}
	}
	key := server + "\x00" + fold(target)
	previous := c.typingSent[key]
	if (state == "done" && previous.state != "active" && previous.state != "paused") || (state != "done" && time.Since(previous.at) < 10*time.Second) {
		return nil
	}
	c.api.mu.Lock()
	// Typing is expendable. Reserve the last five slots for user commands.
	a := c.api
	now := time.Now()
	busy := a.busy > 0 || now.Before(a.nextSend) || now.Before(a.cooldown) ||
		now.Before(a.sendTimes[(a.sendIndex+5)%len(a.sendTimes)].Add(time.Minute)) ||
		now.Before(a.requestTimes[(a.requestIndex+5)%len(a.requestTimes)].Add(time.Minute))
	c.api.mu.Unlock()
	if busy {
		return nil
	}
	if strings.ContainsAny(target, " \r\n\x00") {
		return errors.New("Injected typing target is invalid")
	}
	if err := c.apiSend("/api/v1/networks/"+url.PathEscape(server)+"/raw", map[string]any{
		"line": "@+typing=" + state + " TAGMSG " + target,
	}); err != nil {
		return err
	}
	c.typingSent[key] = typingUpdate{at: time.Now(), state: state}
	return nil
}

func (c *Client) apiInput(id relay.ID, text string) error {
	if text == "" || strings.ContainsAny(text, "\r\n\x00") {
		return errors.New("send one Injected line at a time; line breaks and NUL are not allowed")
	}
	c.mu.Lock()
	b := c.buffers[id]
	if b == nil {
		c.mu.Unlock()
		return errors.New("Injected buffer no longer exists")
	}
	server, target, kind, nick := b.server, b.target, b.wire.Local["type"], c.nicks[b.server]
	c.mu.Unlock()
	base := "/api/v1/networks/" + url.PathEscape(server)
	// Everything said to one person goes through OTR first. It sends the text
	// as ciphertext when they require encryption and runs plain otherwise.
	say := func(peer, body string, action bool) error {
		plain := func() error {
			fields := map[string]any{"target": peer, "text": body}
			if action {
				fields["type"] = "action"
			}
			return c.apiSend(base+"/messages", fields)
		}
		if !otr.Peer(peer) || isChannelName(peer) {
			return plain()
		}
		return c.sendPrivate(server, nick, peer, body, action, plain)
	}
	literal := strings.HasPrefix(text, "//")
	if literal {
		text = text[1:]
	}
	if strings.HasPrefix(text, "/") && !literal {
		command, args, _ := strings.Cut(strings.TrimSpace(text[1:]), " ")
		first, rest, _ := strings.Cut(strings.TrimSpace(args), " ")
		raw := func(line string) error {
			if err := c.guardRaw(server, nick, line); err != nil {
				return err
			}
			return c.apiSend(base+"/raw", map[string]any{"line": line})
		}
		switch strings.ToLower(command) {
		case "me":
			return say(target, args, true)
		case "notice":
			if first == "" || rest == "" {
				return errors.New("use /notice nick message")
			}
			if err := c.refuseIfRequired(server, nick, first); err != nil {
				return err
			}
			return c.apiSend(base+"/messages", map[string]any{"target": first, "text": rest, "type": "notice"})
		case "whois":
			if first == "" {
				return errors.New("use /whois nick")
			}
			return c.apiSend(base+"/raw", map[string]any{"line": "WHOIS " + first})
		case "msg", "query":
			if first == "" {
				return errors.New("use /msg nick message")
			}
			if rest == "" {
				// An empty /query only opens the conversation, so OTR and the
				// window have a buffer to work with before anything is said.
				if !strings.EqualFold(command, "query") {
					return errors.New("use /msg nick message")
				}
				if isChannelName(first) {
					return errors.New("use /join for a channel")
				}
				c.mu.Lock()
				opened := c.open(server, first)
				c.mu.Unlock()
				if opened != nil {
					_, _ = c.apiHistory(opened.wire.ID, 100)
				}
				return nil
			}
			if err := say(first, rest, false); err != nil {
				return err
			}
			if strings.EqualFold(command, "query") {
				c.mu.Lock()
				opened := c.open(server, first)
				c.mu.Unlock()
				if opened != nil {
					_, _ = c.apiHistory(opened.wire.ID, 100)
				}
			}
			return nil
		case "join":
			if first == "" {
				return errors.New("use /join #channel")
			}
			body := map[string]any{"channel": first}
			if rest != "" {
				body["key"] = rest
			}
			return c.apiSend(base+"/join", body)
		case "part":
			channel, reason := target, args
			if first != "" && strings.ContainsAny(first[:1], "#&") {
				channel, reason = first, rest
			}
			return c.apiSend(base+"/part", map[string]any{"channel": channel, "reason": reason})
		case "mode", "invite":
			line, err := irc.ServerLine(target, "/"+strings.ToLower(command), args)
			if err != nil {
				return err
			}
			return raw(line)
		case "kick":
			channel, who, reason := target, first, rest
			if isChannelName(first) {
				channel = first
				who, reason, _ = strings.Cut(strings.TrimSpace(rest), " ")
			}
			if who == "" || !isChannelName(channel) {
				return errors.New("use /kick [#channel] nick [reason]")
			}
			line := "KICK " + channel + " " + who
			if reason != "" {
				line += " :" + reason
			}
			return raw(line)
		case "ctcp":
			if first == "" || rest == "" {
				return errors.New("use /ctcp nick request")
			}
			return raw("PRIVMSG " + first + " :\x01" + rest + "\x01")
		case "close", "buffer":
			if strings.EqualFold(command, "buffer") && strings.TrimSpace(args) != "close" {
				return errors.New("unsupported Injected buffer command")
			}
			if kind == "server" || target == "@status" {
				return errors.New("close the Irkki connection to detach from Injected")
			}
			// Nothing to part from a private chat, so it just leaves our list.
			if kind == "private" {
				c.mu.Lock()
				if c.buffers[id] == b {
					if c.dismissed == nil {
						c.dismissed = map[string]bool{}
					}
					c.dismissed[server+"\x00"+fold(target)] = true
					c.remove(b)
				}
				c.mu.Unlock()
				return nil
			}
			return c.apiSend(base+"/part", map[string]any{"channel": target, "reason": ""})
		case "list":
			return c.apiSend(base+"/raw", map[string]any{"line": strings.TrimSpace("LIST " + args)})
		case "topic":
			if args == "-delete" {
				return raw("TOPIC " + target + " :")
			}
			if args == "" {
				return c.apiSend(base+"/raw", map[string]any{"line": "TOPIC " + target})
			}
			return c.apiSend(base+"/topic", map[string]any{"channel": target, "topic": args})
		case "nick":
			return c.apiSend(base+"/nick", map[string]any{"nick": first})
		case "away":
			return c.apiSend(base+"/away", map[string]any{"message": args})
		case "raw":
			return raw(args)
		default:
			return errors.New("unsupported Injected API command; use /join /part /query /msg /me /notice /nick /whois /topic /mode /invite /kick /ctcp /list /away /raw")
		}
	}
	if kind == "server" || target == "@status" {
		return errors.New("select a channel or private buffer")
	}
	return say(target, text, false)
}
