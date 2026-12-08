package injected

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/relay"
)

// ConnectAPI connects with an Injected API token. It deliberately does not
// open the legacy Socket.IO session used by Connect.
func ConnectAPI(ctx context.Context, cfg relay.Config) (*Client, error) {
	if strings.TrimSpace(cfg.Password) == "" || strings.ContainsAny(cfg.Password, "\r\n\x00") {
		return nil, &irc.AuthError{Reason: "Enter an Injected API token"}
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
	if !cfg.AllowPlain && portNumber == 80 {
		return nil, errors.New("Injected API tokens require TLS")
	}
	scheme := "https"
	if cfg.AllowPlain {
		scheme = "http"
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
	transport := &http.Transport{TLSClientConfig: tlsConfig, DialContext: cfg.DialContext}
	httpClient := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	api := &apiClient{base: scheme + "://" + address, token: strings.TrimSpace(cfg.Password), httpClient: httpClient, paced: true}
	var me struct {
		Username string `json:"username"`
		Token    struct {
			Scopes []string `json:"scopes"`
		} `json:"token"`
	}
	if err := api.request(ctx, http.MethodGet, "/api/v1/me", nil, &me); err != nil {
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
		accountName: me.Username, api: api, ctx: run, cancel: cancel,
		done: make(chan struct{}), events: make(chan relay.Event, 256),
		buffers: map[relay.ID]*buffer{},
		keys:    map[string]relay.ID{}, servers: map[string]json.RawMessage{}, nicks: map[string]string{},
		lastseen: map[string]int64{},
	}
	for _, network := range response.Networks {
		data, _ := json.Marshal(network)
		c.servers[network.ID] = data
		c.nicks[network.ID] = network.Nickname
		c.open(network.ID, "@status")
	}
	// Know who is protected before the first event arrives, so a message or a
	// rename never has to wait on the worker to be handled correctly.
	for _, network := range response.Networks {
		if st, err := c.otrFor(network.ID, network.Nickname); err == nil {
			st.load()
		}
	}
	return c, nil
}

var apiEvents = []string{"message", "notice", "join", "part", "quit", "kick", "nick", "topic", "mode", "typing", "read-state", "connection-state", "channels-sync", "user-list", "channel-info", "error", "raw", "invite", "whois", "ctcp", "wallops", "snotice", "motd", "list", "ban-list", "invite-list", "except-list"}

func (c *Client) runAPI() {
	defer func() {
		if c.done != nil {
			select {
			case <-c.done:
			default:
				close(c.done)
			}
		}
	}()
	events := strings.Join(apiEvents, ",")
	req, err := http.NewRequestWithContext(c.ctx, http.MethodGet, c.api.base+"/api/v1/events?events="+url.QueryEscape(events), nil)
	if err != nil {
		c.emitError(err)
		return
	}
	req.Header.Set("Authorization", "Bearer "+c.api.token)
	req.Header.Set("Accept", "text/event-stream")
	response, err := c.openEventStream(req)
	if err != nil {
		if c.ctx.Err() == nil {
			c.emitError(errors.New("Injected live event stream disconnected"))
		}
		return
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		if response.StatusCode == http.StatusUnauthorized {
			c.emitError(&irc.AuthError{Reason: "Injected API token is expired or revoked"})
		} else {
			c.api.observeLimits(response)
			c.emitError(fmt.Errorf("Injected event stream returned HTTP %d", response.StatusCode))
		}
		return
	}
	// The stream is open before any history request. Read it immediately while
	// hydration runs, merging live and historical lines by their stable identity.
	c.mu.Lock()
	c.apiHydrating = true
	c.mu.Unlock()
	go c.hydrateAPI()
	var name, data string
	overflow := false
	flush := func() {
		if name == "" || data == "" {
			name, data = "", ""
			return
		}
		if slices.Contains(apiEvents, name) {
			mapped := "irc:event:" + name
			c.mu.Lock()
			if c.apiHydrating {
				if len(c.apiPending) >= 4096 {
					c.mu.Unlock()
					c.emitError(errors.New("Injected initial sync exceeded the event buffer; reconnect to resync"))
					overflow = true
					return
				}
				c.apiPending = append(c.apiPending, apiEvent{mapped, json.RawMessage(data)})
			} else {
				c.handle(mapped, json.RawMessage(data))
			}
			c.mu.Unlock()
		}
		name, data = "", ""
	}
	scanner := bufio.NewScanner(response.Body)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case strings.HasPrefix(line, "event:"):
			name = strings.TrimPrefix(strings.TrimPrefix(line, "event:"), " ")
		case strings.HasPrefix(line, "data:"):
			if data != "" {
				data += "\n"
			}
			data += strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " ")
		case line == "":
			flush()
			if overflow {
				return
			}
		}
	}
	if c.ctx.Err() == nil {
		err := scanner.Err()
		if err == nil {
			err = io.EOF
		}
		c.emitError(fmt.Errorf("Injected event stream failed: %w", err))
	}
}

type apiEvent struct {
	name string
	data json.RawMessage
}

func (c *Client) hydrateAPI() {
	c.mu.Lock()
	servers := make([]string, 0, len(c.servers))
	for server := range c.servers {
		servers = append(servers, server)
	}
	c.mu.Unlock()
	// Networks are independent, so a few load side by side. The pacer still
	// holds the total to the server's budget.
	forEachParallel(c.ctx, apiNetworkWorkers, servers, c.hydrateNetwork)
	if c.ctx.Err() != nil {
		return
	}
	c.mu.Lock()
	c.apiHydrating = false
	c.syncReady = true
	for _, event := range c.apiPending {
		c.handle(event.name, event.data)
	}
	c.apiPending = nil
	c.mu.Unlock()
}

func (c *Client) hydrateNetwork(server string) {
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
	c.mu.Lock()
	if ok {
		delete(c.readPending, server)
		c.hotlist()
	}
	raw, exists := c.servers[server]
	var network Network
	_ = json.Unmarshal(raw, &network)
	if exists {
		c.handle("irc:event:connection-state", mustJSON(map[string]any{"serverId": server, "status": network.State.Status, "nickname": network.State.Nickname}))
	}
	c.mu.Unlock()
	if !exists {
		return
	}
	// Buffers open first, so the sidebar fills after two requests. History
	// then loads for the status buffer and queries before channels, a few at a
	// time. Member lists come last: the nicklist only matters once a channel is
	// on screen, and channels-sync already carries them when a network connects.
	var channels struct {
		Channels []struct {
			Name  string `json:"name"`
			Topic string `json:"topic"`
		} `json:"channels"`
	}
	var buffers struct {
		Channels []string `json:"channels"`
		Queries  []string `json:"queries"`
	}
	base := "/api/v1/networks/" + url.PathEscape(server)
	var lists sync.WaitGroup
	lists.Add(2)
	go func() {
		defer lists.Done()
		if c.api.request(c.ctx, http.MethodGet, base+"/channels", nil, &channels) != nil {
			channels.Channels = nil
		}
	}()
	go func() {
		defer lists.Done()
		if c.api.request(c.ctx, http.MethodGet, base+"/buffers", nil, &buffers) != nil {
			buffers.Queries = nil
		}
	}()
	lists.Wait()
	targets := []string{"@status"}
	topics := map[string]string{}
	// /buffers lists every nick that ever had PM history, but the web app only
	// shows conversations you left open and the API can't say which. Open the
	// ones that look live and let the rest appear when someone writes or you
	// run /query.
	live := make([]bool, len(buffers.Queries))
	positions := make([]int, len(buffers.Queries))
	for i := range positions {
		positions[i] = i
	}
	forEachParallel(c.ctx, apiHydrationWorkers, positions, func(i int) {
		live[i] = c.apiQueryLive(server, buffers.Queries[i])
	})
	for i, target := range buffers.Queries {
		if live[i] {
			targets = append(targets, target)
		}
	}
	for _, channel := range channels.Channels {
		targets = append(targets, channel.Name)
		topics[channel.Name] = channel.Topic
	}
	opened := make([]relay.ID, 0, len(targets))
	for _, target := range targets {
		if id, ok := c.apiOpen(server, target, topics[target]); ok {
			opened = append(opened, id)
		}
	}
	forEachParallel(c.ctx, apiHydrationWorkers, opened, func(id relay.ID) {
		if response, err := c.apiHistory(id, 100); err == nil {
			c.queue(response)
		}
		c.apiBackfillUnread(id)
	})
	names := make([]string, 0, len(channels.Channels))
	for _, channel := range channels.Channels {
		names = append(names, channel.Name)
	}
	go func() {
		forEachParallel(c.ctx, apiHydrationWorkers, names, func(name string) { c.apiMembers(server, name) })
	}()
}

// apiQueryRecency is how recent a private conversation must be to reopen at
// startup when everything in it has been read.
const apiQueryRecency = 7 * 24 * time.Hour

// apiQueryLive reports whether a private conversation should open on connect:
// it has messages newer than its read marker, or its last message is recent.
// A conversation with no marker has never been read anywhere, so an old one
// counts as stale rather than unread.
func (c *Client) apiQueryLive(server, target string) bool {
	var result struct {
		Messages []struct {
			Timestamp int64 `json:"timestamp"`
		} `json:"messages"`
	}
	path := "/api/v1/networks/" + url.PathEscape(server) + "/messages?limit=1&target=" + url.QueryEscape(target)
	if err := c.api.request(c.ctx, http.MethodGet, path, nil, &result); err != nil || len(result.Messages) == 0 {
		return false
	}
	last := result.Messages[len(result.Messages)-1].Timestamp
	c.mu.Lock()
	seen := c.lastseen[server+":"+strings.ToLower(target)]
	c.mu.Unlock()
	return (seen > 0 && last > seen) || time.Since(time.UnixMilli(last)) < apiQueryRecency
}

// apiBackfillUnread pages further back when the first 100 messages are all
// newer than the read marker, so a busy channel shows its real unread count
// instead of stopping at the size of the first page.
func (c *Client) apiBackfillUnread(id relay.ID) {
	for range 4 {
		c.mu.Lock()
		b := c.buffers[id]
		if b == nil || len(b.wire.Lines) == 0 || len(b.wire.Lines) >= 1000 {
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
		response, err := c.apiHistoryPage(id, 500, true)
		if err != nil {
			return
		}
		c.queue(response)
		c.mu.Lock()
		grew := b != nil && len(c.buffers[id].wire.Lines) > before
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
		ReadState []struct {
			Target            string `json:"target"`
			LastReadTimestamp int64  `json:"lastReadTimestamp"`
		} `json:"readState"`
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
		if marker.Target == "" {
			continue
		}
		key := server + ":" + strings.ToLower(marker.Target)
		c.lastseen[key] = max(c.lastseen[key], marker.LastReadTimestamp)
	}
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
	path := "/api/v1/networks/" + url.PathEscape(server) + "/read-state"
	var result struct {
		LastReadTimestamp int64 `json:"lastReadTimestamp"`
	}
	if err := c.api.request(c.ctx, http.MethodPut, path, body, &result); err != nil {
		return err
	}
	c.mu.Lock()
	if result.LastReadTimestamp > 0 {
		c.lastseen[key] = max(c.lastseen[key], result.LastReadTimestamp)
	}
	c.hotlist()
	c.mu.Unlock()
	return nil
}

// apiOpen creates the buffer without loading its history.
func (c *Client) apiOpen(server, target, topic string) (relay.ID, bool) {
	if strings.TrimSpace(target) == "" {
		return 0, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	b := c.open(server, target)
	if b == nil {
		return 0, false
	}
	if topic != "" {
		b.wire.Title = topic
		c.queue(wireResponse("buffer", b.wire.ID, c.snapshot(b), "buffer_updated"))
	}
	return b.wire.ID, true
}

func (c *Client) apiMembers(server, channel string) {
	var result struct {
		Members []struct {
			Nick   string   `json:"nick"`
			Prefix string   `json:"prefix"`
			Modes  []string `json:"modes"`
		} `json:"members"`
	}
	path := "/api/v1/networks/" + url.PathEscape(server) + "/members?channel=" + url.QueryEscape(channel)
	if err := c.api.request(c.ctx, http.MethodGet, path, nil, &result); err != nil {
		return
	}
	c.mu.Lock()
	b := c.buffers[c.keys[server+"\x00"+fold(channel)]]
	if b != nil {
		b.memberModes = map[string]string{}
		nicks := make([]relay.Nick, 0, len(result.Members))
		for _, member := range result.Members {
			b.memberModes[fold(member.Nick)] = strings.Join(member.Modes, "")
			nicks = append(nicks, relay.Nick{Name: member.Nick, Prefix: member.Prefix, Visible: true})
		}
		b.wire.Root = relay.Group{ID: b.wire.ID, Nicks: nicks}
		c.queue(wireResponse("buffer", b.wire.ID, c.snapshot(b), "nicklist_changed"))
	}
	c.mu.Unlock()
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
	if older && page.loaded && page.exhausted {
		c.mu.Lock()
		defer c.mu.Unlock()
		return wireResponse("buffer", id, c.snapshot(b), ""), nil
	}
	var result struct {
		Messages   []map[string]json.RawMessage `json:"messages"`
		NextBefore *string                      `json:"nextBefore"`
	}
	path := "/api/v1/networks/" + url.PathEscape(server) + "/messages?target=" + url.QueryEscape(target) + "&limit=" + strconv.Itoa(min(500, max(1, count)))
	if older && page.loaded && page.cursor != "" {
		path += "&before=" + url.QueryEscape(page.cursor)
	}
	if err := c.api.request(c.ctx, http.MethodGet, path, nil, &result); err != nil {
		return relay.Response{}, err
	}
	if !page.loaded || older {
		page.loaded = true
		page.exhausted = result.NextBefore == nil
		if result.NextBefore != nil {
			page.cursor = *result.NextBefore
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.buffers[id] != b {
		return relay.Response{}, errors.New("Injected buffer no longer exists")
	}
	var newest int64
	for _, message := range result.Messages {
		c.line(b, message, true)
		newest = max(newest, number(message, "timestamp"))
	}
	slices.SortStableFunc(b.wire.Lines, func(a, b relay.Line) int {
		at, _ := time.Parse(time.RFC3339Nano, a.Date)
		bt, _ := time.Parse(time.RFC3339Nano, b.Date)
		return at.Compare(bt)
	})
	if b.floor == 0 && c.lastseen[server+":"+strings.ToLower(target)] == 0 && !c.readPending[server] {
		b.floor = newest
	}
	c.hotlist()
	return wireResponse("buffer", id, c.snapshot(b), ""), nil
}

func (c *Client) apiSend(path string, body any) error {
	if strings.HasSuffix(path, "/messages") {
		if fields, ok := body.(map[string]any); ok {
			if text, ok := fields["text"].(string); ok && (text == "" || len(text) > 400) {
				return errors.New("Injected messages may contain at most 400 UTF-8 bytes")
			}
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
	busy := time.Now().Before(c.api.nextSend) || time.Now().Before(c.api.cooldown)
	c.api.mu.Unlock()
	if busy {
		return nil
	}
	if strings.ContainsAny(target, " \r\n\x00") {
		return errors.New("Injected typing target is invalid")
	}
	if err := c.apiSend("/api/v1/networks/"+url.PathEscape(server)+"/raw", map[string]string{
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
			return c.apiSend(base+"/part", map[string]any{"channel": target, "reason": args})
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
					c.remove(b)
				}
				c.mu.Unlock()
				return nil
			}
			return c.apiSend(base+"/part", map[string]any{"channel": target, "reason": ""})
		case "list":
			return c.apiSend(base+"/raw", map[string]any{"line": strings.TrimSpace("LIST " + args)})
		case "topic":
			if args == "" {
				return c.apiSend(base+"/raw", map[string]any{"line": "TOPIC " + target})
			}
			return c.apiSend(base+"/topic", map[string]any{"channel": target, "topic": args})
		case "nick":
			return c.apiSend(base+"/nick", map[string]any{"nick": first})
		case "away":
			return c.apiSend(base+"/away", map[string]any{"message": args})
		case "raw":
			if len(args) > 510 {
				return errors.New("Injected raw lines may contain at most 510 UTF-8 bytes")
			}
			if err := c.guardRaw(server, nick, args); err != nil {
				return err
			}
			return c.apiSend(base+"/raw", map[string]any{"line": args})
		default:
			return errors.New("unsupported Injected API command; use /join /part /query /msg /me /nick /topic /away /raw")
		}
	}
	if kind == "server" || target == "@status" {
		return errors.New("select a channel or private buffer")
	}
	return say(target, text, false)
}

func (c *Client) openEventStream(req *http.Request) (*http.Response, error) {
	for {
		if err := c.api.wait(c.ctx, false); err != nil {
			return nil, err
		}
		response, err := c.api.httpClient.Do(req)
		if err != nil {
			return nil, err
		}
		c.api.observeLimits(response)
		if response.StatusCode != http.StatusTooManyRequests {
			return response, nil
		}
		response.Body.Close()
	}
}
