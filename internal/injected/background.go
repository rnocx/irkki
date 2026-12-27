package injected

// Private conversations are listed at connect, but their history is not
// needed until someone looks. It loads here, one request at a time and only
// while the API has nothing better to do. Opening a conversation fetches it
// at once, ahead of this queue.

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/rnocx/irkki/internal/relay"
)

// apiQueryRoom caps the buffers that listing old conversations may take, so
// channels and people who write later still fit in the 512 a session holds.
const apiQueryRoom = 384

type lazyHistory struct {
	id relay.ID
	// since is set to fill the gap after a reconnect in a conversation that
	// already has its history.
	since int64
	// wait is how long the last failed attempt at that gap was put off.
	wait time.Duration
}

type backgroundQueue struct {
	mu              sync.Mutex
	items           []lazyHistory
	running, active bool
	retrying        int
}

func (c *Client) enqueueHistory(items ...lazyHistory) {
	q := &c.background
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, item := range items {
		// An item already waiting keeps the earlier gap.
		i := slices.IndexFunc(q.items, func(old lazyHistory) bool { return old.id == item.id })
		switch {
		case i < 0:
			q.items = append(q.items, item)
		case item.since > 0 && item.since < q.items[i].since:
			q.items[i].since = item.since
		}
	}
	if !q.running && len(q.items) > 0 {
		q.running = true
		go c.runBackground()
	}
}

func (c *Client) runBackground() {
	q := &c.background
	for {
		// Only this worker removes items. Stop before reserving another rate
		// limit interval when the last conversation has finished.
		q.mu.Lock()
		if len(q.items) == 0 {
			q.running = false
			q.mu.Unlock()
			return
		}
		q.mu.Unlock()
		// Events are held while the initial state or a gap is loading; wait
		// for that, which the user is looking at.
		c.mu.Lock()
		loading := !c.syncReady || c.apiHydrating
		c.mu.Unlock()
		if loading {
			if waitAPI(c.ctx, 50*time.Millisecond) != nil {
				return
			}
			continue
		}
		if c.api.waitBackground(c.ctx) != nil {
			return
		}
		q.mu.Lock()
		item := q.items[0]
		q.items = q.items[1:]
		q.active = true
		q.mu.Unlock()
		c.loadLazy(item)
		q.mu.Lock()
		q.active = false
		q.mu.Unlock()
	}
}

func (c *Client) loadLazy(item lazyHistory) {
	c.mu.Lock()
	b := c.buffers[item.id]
	c.mu.Unlock()
	if b == nil {
		return // closed meanwhile
	}
	if item.since > 0 {
		if retryable(c.backfill(item.id, item.since, item.wait > 0)) {
			c.retryLazy(item)
		}
		return
	}
	if c.historyLoaded(item.id) {
		return // the user opened it first
	}
	response, err := c.apiHistory(item.id, 100)
	if err != nil {
		if c.ctx.Err() == nil {
			c.mu.Lock()
			c.notice(b.server, "Injected: could not load history for "+b.target+": "+err.Error())
			c.mu.Unlock()
		}
		return
	}
	c.queue(response)
	c.apiBackfillUnread(item.id, func() bool { return c.api.waitBackground(c.ctx) == nil })
}

// historyLoaded reports whether a buffer has had its history.
func (c *Client) historyLoaded(id relay.ID) bool {
	c.historyMu.Lock()
	page := c.historyPages[id]
	c.historyMu.Unlock()
	if page == nil {
		return false
	}
	page.mu.Lock()
	defer page.mu.Unlock()
	return page.loaded
}

// listQueries opens a buffer for every private conversation the account has,
// those read most recently first, without asking for any history. It returns
// the ones it opened.
func (c *Client) listQueries(server string, queries []string) []relay.ID {
	c.mu.Lock()
	seen := func(target string) int64 { return c.lastseen[server+":"+strings.ToLower(target)] }
	queries = slices.Clone(queries)
	slices.SortStableFunc(queries, func(a, b string) int {
		return time.UnixMilli(seen(b)).Compare(time.UnixMilli(seen(a)))
	})
	var opened []relay.ID
	left := 0
	for _, target := range queries {
		key := server + "\x00" + fold(target)
		if strings.TrimSpace(target) == "" || c.dismissed[key] {
			continue
		}
		_, known := c.keys[key]
		if !known && len(c.buffers) >= apiQueryRoom {
			left++
			continue
		}
		if b := c.open(server, target); b != nil {
			opened = append(opened, b.wire.ID)
		}
	}
	if left > 0 {
		c.notice(server, fmt.Sprintf("Injected: %d older private conversations are not listed; /query nick opens one", left))
	}
	c.mu.Unlock()
	return opened
}

// retryLazy queues a gap that failed to load again, after a while.
func (c *Client) retryLazy(item lazyHistory) {
	base := c.api.retryBase
	if base <= 0 {
		base = fillRetryBase
	}
	item.wait = max(base, min(2*item.wait, fillRetryMax))
	q := &c.background
	q.mu.Lock()
	q.retrying++
	q.mu.Unlock()
	time.AfterFunc(item.wait, func() {
		q.mu.Lock()
		q.retrying--
		q.mu.Unlock()
		if c.ctx.Err() == nil {
			c.enqueueHistory(item)
		}
	})
}
