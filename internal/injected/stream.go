package injected

// The live event stream. Injected does not replay events, so after a drop the
// client opens a new stream and fills the gap from history.

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
)

var apiEvents = []string{"message", "notice", "join", "part", "quit", "kick", "nick", "topic", "mode", "typing", "read-state", "connection-state", "channels-sync", "user-list", "channel-info", "error", "raw", "invite", "whois", "ctcp", "wallops", "snotice", "motd", "list", "ban-list", "invite-list", "except-list"}

const (
	streamRetryBase = time.Second
	streamRetryMax  = 30 * time.Second
	// streamRetries is how many reconnects in a row may fail before the
	// session is reported lost and the frontend starts over.
	streamRetries = 5
	// streamIdle is three missed keep-alives; the server pings every 25 s.
	streamIdle = 75 * time.Second
	// streamHealthy is how long a stream must last to reset the failure count.
	streamHealthy = 30 * time.Second
	// A channels-sync carries every member of every channel on one line.
	maxEventBytes = 16 << 20
	// streamBusyWait is the least wait when all five streams are taken.
	streamBusyWait = 5 * time.Second
	// networkListEvery is how often the network list is read again. No event
	// reports a change made elsewhere, such as a rename on the website.
	networkListEvery = 5 * time.Minute
)

var errSyncOverflow = errors.New("Injected initial sync exceeded the event buffer; reconnect to resync")

type apiEvent struct {
	name string
	data json.RawMessage
}

type streamState struct {
	opened bool          // a stream has been established before
	resync chan struct{} // asks the syncer to fill a gap
	wake   chan struct{} // the computer was asleep
	woke   bool          // the last stream was ended for that reason
}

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
	base := c.api.retryBase
	if base <= 0 {
		base = streamRetryBase
	}
	state := &streamState{resync: make(chan struct{}, 1), wake: make(chan struct{}, 1)}
	watching, stopWatching := context.WithCancel(c.ctx)
	defer stopWatching()
	go c.watchWake(watching, state.wake)
	failures := 0
	for {
		started := time.Now()
		received, err := c.readStream(state)
		if c.ctx.Err() != nil {
			return
		}
		// The first connection is the frontend's to retry, and nothing makes a
		// rejected token or request better by asking again.
		if !state.opened || fatalStreamError(err) {
			c.emitError(err)
			return
		}
		if state.woke || received && time.Since(started) >= streamHealthy {
			failures = 0
		}
		failures++
		if failures > streamRetries {
			c.emitError(fmt.Errorf("Injected event stream failed: %w", err))
			return
		}
		// Pooled connections have probably died with this one.
		c.api.httpClient.CloseIdleConnections()
		c.setStream(false)
		if failures == 1 {
			c.mu.Lock()
			c.notice("", "Injected: live connection lost, reconnecting")
			c.mu.Unlock()
		}
		delay := time.NewTimer(min(base<<(failures-1), streamRetryMax))
		select {
		case <-c.ctx.Done():
			delay.Stop()
			return
		case <-state.wake:
			// Asleep while waiting: start over and try at once.
			delay.Stop()
			failures = 0
			c.api.httpClient.CloseIdleConnections()
		case <-delay.C:
		}
	}
}

func fatalStreamError(err error) bool {
	var auth *irc.AuthError
	var status *apiError
	if errors.As(err, &auth) || errors.Is(err, errSyncOverflow) {
		return true
	}
	return errors.As(err, &status) && status.status >= 400 && status.status < 500 && status.status != http.StatusRequestTimeout && status.status != http.StatusTooManyRequests
}

// readStream holds one event stream open until it ends. received reports
// whether the server sent anything on it.
func (c *Client) readStream(state *streamState) (received bool, err error) {
	ctx, cancel := context.WithCancel(c.ctx)
	// A suspend leaves a connection that looks open and delivers nothing.
	state.woke = false
	var woke atomic.Bool
	waking := make(chan struct{})
	go func() {
		defer close(waking)
		select {
		case <-state.wake:
			woke.Store(true)
			cancel()
		case <-ctx.Done():
		}
	}()
	defer func() {
		cancel()
		<-waking
		state.woke = woke.Load()
	}()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.api.base+"/api/v1/events?events="+url.QueryEscape(strings.Join(apiEvents, ",")), nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Authorization", "Bearer "+c.api.token)
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("Cache-Control", "no-cache")
	response, err := c.openEventStream(req)
	if err != nil {
		return false, fmt.Errorf("Injected live event stream disconnected: %w", withoutURL(err))
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return false, responseError(response)
	}

	// The stream is open before any history request. Read it immediately while
	// history loads, merging live and historical lines by their stable identity.
	c.mu.Lock()
	c.apiHydrating = true
	c.streamDown = false
	c.streamLive.Store(true)
	c.mu.Unlock()
	if !state.opened {
		state.opened = true
		go c.syncLoop(state.resync)
	} else {
		select {
		case state.resync <- struct{}{}:
		default:
		}
	}

	idle := c.api.idle
	if idle <= 0 {
		idle = streamIdle
	}
	// A connection that died silently delivers no error, only silence.
	watchdog := time.AfterFunc(idle, cancel)
	defer watchdog.Stop()

	var name, data string
	scanner := bufio.NewScanner(response.Body)
	scanner.Buffer(make([]byte, 4096), maxEventBytes)
	for scanner.Scan() {
		watchdog.Reset(idle)
		received = true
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
			if name != "" && data != "" && !c.dispatch(name, data) {
				return received, errSyncOverflow
			}
			name, data = "", ""
		}
	}
	err = scanner.Err()
	switch {
	case woke.Load():
		err = errors.New("the computer was asleep")
	case ctx.Err() != nil && c.ctx.Err() == nil:
		// Only the watchdog cancels here. The cancelled read can end as a
		// plain EOF as well as with an error.
		err = errors.New("no data or keep-alive received")
	case err == nil:
		err = io.EOF
	}
	return received, fmt.Errorf("Injected event stream failed: %w", withoutURL(err))
}

// dispatch delivers one event, or holds it while history is loading. It
// returns false when too many are waiting.
func (c *Client) dispatch(name, data string) bool {
	if !slices.Contains(apiEvents, name) {
		return true // ready, and anything added to the API later
	}
	mapped := "irc:event:" + name
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.apiHydrating {
		c.handle(mapped, json.RawMessage(data))
		return true
	}
	if len(c.apiPending) >= 4096 {
		return false
	}
	c.apiPending = append(c.apiPending, apiEvent{mapped, json.RawMessage(data)})
	return true
}

func (c *Client) openEventStream(req *http.Request) (*http.Response, error) {
	told := false
	for {
		if err := c.api.wait(c.ctx, false); err != nil {
			return nil, err
		}
		response, err := c.api.httpClient.Do(req)
		if err != nil {
			return nil, err
		}
		if response.StatusCode != http.StatusTooManyRequests {
			c.api.observeLimits(response)
			return response, nil
		}
		var failure struct {
			Code string `json:"code"`
		}
		_ = json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(&failure)
		response.Body.Close()
		if failure.Code != "too_many_streams" {
			c.api.observeLimits(response)
			continue
		}
		// Only the stream is refused, so this must not pause other requests.
		if !told {
			told = true
			c.mu.Lock()
			c.notice("", "Injected: this API token already has 5 live connections; waiting for one to close")
			c.mu.Unlock()
		}
		least := streamBusyWait
		if c.api.retryBase > 0 {
			least = c.api.retryBase
		}
		if err := waitAPI(c.ctx, max(retryDelay(response.Header), least)); err != nil {
			return nil, err
		}
	}
}

// noticeTag marks the client's own words, apart from the server's.
const noticeTag = "irkki_notice"

// notice writes a client status line to one network's status buffer, or to all
// of them when server is empty. The caller holds c.mu.
func (c *Client) notice(server, text string) {
	servers := []string{server}
	if server == "" {
		servers = servers[:0]
		for id := range c.servers {
			servers = append(servers, id)
		}
	}
	for _, id := range servers {
		b := c.open(id, "@status")
		if b == nil {
			continue
		}
		// A local note is not network activity: it must not move read markers
		// or the point history is backfilled from.
		latest := b.latest
		// Not an irc_ tag: these are the client's own words, which relay guests
		// don't get.
		c.eventLine(b, noticeTag, text, nil)
		b.latest = latest
	}
}

// syncLoop loads the initial state, then fills the gap after each reconnect.
func (c *Client) syncLoop(resync <-chan struct{}) {
	c.reportProgress(SyncLoading)
	complete := c.hydrateAPI()
	every := c.api.listEvery
	if every <= 0 {
		every = networkListEvery
	}
	list := time.NewTicker(every)
	defer list.Stop()
	base := c.api.retryBase
	if base <= 0 {
		base = fillRetryBase
	}
	var retry <-chan time.Time
	wait := base
	if complete {
		c.reportSynced()
	} else {
		c.reportProgress(SyncPartial)
		c.markGaps()
		retry = time.After(wait)
	}
	fill := func() {
		retry = nil
		ok := c.resync()
		c.mu.Lock()
		c.fillFailed = !ok
		c.mu.Unlock()
		if ok {
			wait = base
			return
		}
		c.reportProgress(SyncPartial)
		retry = time.After(wait)
		wait = min(2*wait, fillRetryMax)
	}
	for {
		select {
		case <-list.C:
			c.refreshNetworks()
		case <-c.ctx.Done():
			return
		case <-c.done:
			return
		case <-resync:
			c.reportProgress(SyncLoading)
			c.mu.Lock()
			c.apiHydrating = true
			c.mu.Unlock()
			c.markGaps()
			fill()
			c.finishSync()
			if retry == nil {
				c.reportSynced()
			}
		case <-retry:
			// Live events are not held this time: the marks keep the gap.
			fill()
			if retry == nil {
				c.reportSynced()
			}
		}
	}
}

// finishSync releases the events held while history loaded.
func (c *Client) finishSync() {
	if c.ctx.Err() != nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.apiHydrating = false
	c.syncReady = true
	for _, event := range c.apiPending {
		c.handle(event.name, event.data)
	}
	c.apiPending = nil
}

// resync brings networks, channels, read markers and history up to date after
// events were missed. It returns false when something failed that is worth
// asking for again.
func (c *Client) resync() bool {
	c.mu.Lock()
	known := map[string]bool{}
	for server := range c.servers {
		known[server] = true
	}
	c.mu.Unlock()
	networks, err := c.ListNetworks(c.ctx)
	if err != nil {
		c.mu.Lock()
		if !c.fillFailed {
			c.notice("", "Injected: could not refresh networks: "+err.Error())
		}
		c.mu.Unlock()
		return !retryable(err)
	}
	var existing []Network
	listed := map[string]bool{}
	for _, network := range networks {
		listed[network.ID] = true
		if known[network.ID] {
			existing = append(existing, network)
		} else {
			c.registerNetwork(network) // hydrates it too
		}
	}
	c.mu.Lock()
	for server := range known {
		if !listed[server] {
			c.removeNetwork(server)
		}
	}
	c.queue(networksChanged())
	c.mu.Unlock()
	var failed atomic.Bool
	forEachParallel(c.ctx, apiNetworkWorkers, existing, func(network Network) {
		if !c.resyncNetwork(network) {
			failed.Store(true)
		}
	})
	return !failed.Load()
}

func (c *Client) resyncNetwork(network Network) bool {
	var failed atomic.Bool
	server := network.ID
	c.mu.Lock()
	c.handle("irc:event:connection-state", mustJSON(map[string]any{"serverId": server, "status": network.State.Status, "nickname": network.State.Nickname}))
	c.mu.Unlock()
	c.registerNetwork(network)
	if !c.apiReadState(server) {
		failed.Store(true)
	}

	base := "/api/v1/networks/" + url.PathEscape(server)
	var channels struct {
		Channels json.RawMessage `json:"channels"`
	}
	var joined []namedEntry
	listed := false
	if err := c.api.request(c.ctx, http.MethodGet, base+"/channels", nil, &channels); err == nil {
		joined, listed = namedList(channels.Channels)
	} else if retryable(err) {
		failed.Store(true)
	}
	current := map[string]bool{}
	for _, channel := range joined {
		current[fold(channel.name)] = true
		c.apiOpen(server, channel)
	}

	var buffers struct {
		Queries json.RawMessage `json:"queries"`
	}
	if err := c.api.request(c.ctx, http.MethodGet, base+"/buffers", nil, &buffers); retryable(err) {
		failed.Store(true)
	}

	var open, private []relay.ID
	since := map[relay.ID]int64{}
	c.mu.Lock()
	for id, b := range c.buffers {
		if b.server != server {
			continue
		}
		// Channels left while we weren't listening. A disconnected network
		// lists none, which says nothing about what to close.
		if listed && network.State.Status == "connected" && b.wire.Local["type"] == "channel" && !current[fold(b.target)] {
			c.removeLeft(b)
			continue
		}
		// Reading it again would repeat its joins and parts.
		if c.filled[id] {
			continue
		}
		since[id] = c.gaps[id]
		if b.wire.Local["type"] == "private" {
			private = append(private, id)
		} else {
			open = append(open, id)
		}
	}
	c.mu.Unlock()
	// Conversations that started during the gap are listed, and private ones
	// are brought up to date in the background.
	var lazy []lazyHistory
	for _, id := range private {
		if c.historyLoaded(id) {
			lazy = append(lazy, lazyHistory{id: id, since: since[id]})
		} else {
			lazy = append(lazy, lazyHistory{id: id})
		}
		c.closeGap(id) // the background queue has it now
	}
	for _, id := range c.listQueries(server, stringList(buffers.Queries)) {
		if _, known := since[id]; !known {
			lazy = append(lazy, lazyHistory{id: id})
		}
	}
	forEachParallel(c.ctx, apiHydrationWorkers, open, func(id relay.ID) {
		if err := c.backfill(id, since[id], false); retryable(err) {
			failed.Store(true)
		} else {
			c.closeGap(id)
		}
	})
	c.enqueueHistory(lazy...)
	forEachParallel(c.ctx, apiHydrationWorkers, joined, func(channel namedEntry) {
		if retryable(c.apiMembers(server, channel.name)) {
			failed.Store(true)
		}
	})
	return !failed.Load()
}

// Allow short pages, but bound work if the service never ends a cursor chain.
const backfillPages = 20

// backfill merges the history written since the newest line we hold.
func (c *Client) backfill(id relay.ID, since int64, quiet bool) error {
	c.mu.Lock()
	b := c.buffers[id]
	if b == nil {
		c.mu.Unlock()
		return nil
	}
	server, target := b.server, b.target
	c.mu.Unlock()
	cursor, limit := "", 100
	loaded := 0
	var pages [][]map[string]json.RawMessage
	visited := map[string]bool{}
	for page := 0; page < backfillPages; page++ {
		messages, next, err := c.fetchHistory(server, target, limit, cursor)
		if err != nil {
			if c.ctx.Err() == nil {
				c.mu.Lock()
				if !c.fillFailed && !quiet {
					c.notice(server, "Injected: could not reload history for "+target+": "+err.Error())
				}
				c.mu.Unlock()
			}
			return err
		}
		pages = append(pages, messages)
		loaded += len(messages)
		// History is oldest first within each page. Avoid exposing a partial
		// window if a later request fails or the user closes the buffer.
		if since == 0 || next == "" || len(messages) > 0 && number(messages[0], "timestamp") <= since {
			break
		}
		if visited[next] || (page+1 == backfillPages && loaded < historyLimit) {
			return errors.New("Injected history gap could not be filled within the page limit")
		}
		if loaded >= historyLimit {
			break
		}
		visited[next] = true
		cursor, limit = next, 500
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.buffers[id] != b {
		return nil
	}
	occurrences := motdOccurrences{}
	// Merge oldest page first so even tied timestamps retain server order.
	for i := len(pages) - 1; i >= 0; i-- {
		for _, message := range pages[i] {
			if since > 0 && number(message, "timestamp") <= since && !messageKind(str(message, "type")) {
				continue
			}
			c.mergeLine(b, message, true, occurrences)
		}
	}
	c.sortLines(b)
	c.hotlist()
	c.queue(wireResponse("buffer", id, c.snapshot(b), ""))
	return nil
}

// fetchHistory reads one page of a buffer's history, newest page first.
func (c *Client) fetchHistory(server, target string, limit int, before string) ([]map[string]json.RawMessage, string, error) {
	var result struct {
		Messages   []map[string]json.RawMessage `json:"messages"`
		NextBefore json.RawMessage              `json:"nextBefore"`
	}
	path := "/api/v1/networks/" + url.PathEscape(server) + "/messages?target=" + url.QueryEscape(target) + "&limit=" + fmt.Sprint(min(500, max(1, limit)))
	if before != "" {
		path += "&before=" + url.QueryEscape(before)
	}
	if err := c.api.request(c.ctx, http.MethodGet, path, nil, &result); err != nil {
		return nil, "", err
	}
	for _, message := range result.Messages {
		if isTimeString(message["timestamp"]) {
			c.stringTimes.Store(true)
		}
	}
	return result.Messages, scalar(result.NextBefore), nil
}

func (c *Client) sortLines(b *buffer) {
	slices.SortStableFunc(b.wire.Lines, func(a, b relay.Line) int {
		at, _ := time.Parse(time.RFC3339Nano, a.Date)
		bt, _ := time.Parse(time.RFC3339Nano, b.Date)
		return at.Compare(bt)
	})
	b.trimHistory()
}

// removeNetwork drops a network and its buffers. The caller holds c.mu.
func (c *Client) removeNetwork(id string) {
	if _, ok := c.servers[id]; !ok {
		return
	}
	c.generation++
	if c.gone == nil {
		c.gone = map[string]bool{}
	}
	c.gone[id] = true
	delete(c.servers, id)
	delete(c.nicks, id)
	for _, b := range c.buffers {
		if b.server == id {
			c.remove(b)
		}
	}
	c.queue(wireResponse("network-removed", 0, NetworkUpdate{ID: id}, ""))
}
