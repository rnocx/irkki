package injected

// Carrying on after the connection, or the computer, stopped for a while.

import (
	"context"
	"time"

	"github.com/rnocx/irkki/internal/relay"
)

// SyncState is the body of a "sync-state" response.
type SyncState struct {
	State string `json:"state"`
}

const (
	// SyncReconnecting means the live connection was lost and what was said
	// since has not all been loaded.
	SyncReconnecting = "reconnecting"
	SyncLoading      = "synchronizing"
	SyncPartial      = "partial"
	// SyncConnected means foreground synchronization completed.
	SyncConnected = "connected"
)

const (
	// wakeEvery is how often the wall clock is checked, and wakeSlack how late
	// a check must be to count as a suspend.
	wakeEvery = 5 * time.Second
	wakeSlack = 20 * time.Second
	// A gap that failed to load is tried again, waiting longer each time.
	fillRetryBase = 5 * time.Second
	fillRetryMax  = time.Minute
)

// slept reports whether the wall clock moved much further between two checks
// than the ticker that made them. Go timers stand still while macOS sleeps, so
// this is how a suspend shows.
func slept(last, now time.Time, every time.Duration) bool {
	// Round drops the monotonic reading, which stands still too.
	return now.Round(0).Sub(last.Round(0)) > every+wakeSlack
}

// watchWake signals wake after each suspend.
func (c *Client) watchWake(ctx context.Context, wake chan<- struct{}) {
	every, now := c.api.wakeEvery, c.api.now
	if every <= 0 {
		every = wakeEvery
	}
	if now == nil {
		now = time.Now
	}
	expiry := millis(c.api.account.Token.ExpiresAt)
	warned := 0
	checkExpiry := func(at time.Time) {
		if level, msg := expiryWarning(expiry, at); level > warned {
			warned = level
			c.queue(wireResponse("injected-expiry", 0, msg, ""))
		}
	}
	last := now()
	checkExpiry(last)
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		at := now()
		checkExpiry(at)
		if slept(last, at, every) {
			select {
			case wake <- struct{}{}:
			default:
			}
		}
		last = at
	}
}

// setStream records whether the live stream is up, and tells the frontend when
// it goes down.
func (c *Client) setStream(up bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.streamDown = !up
	c.streamLive.Store(up)
	if !up {
		c.syncPhase.Store(SyncReconnecting)
		c.queue(wireResponse("sync-state", 0, SyncState{State: SyncReconnecting}, ""))
	}
}

func (s SyncState) Label() string {
	switch s.State {
	case SyncReconnecting:
		return "Reconnecting"
	case SyncLoading:
		return "Synchronizing"
	case SyncPartial:
		return "Partially synchronized"
	case SyncConnected:
		return "Connected"
	}
	return ""
}

func (c *Client) reportSynced() { c.reportProgress(SyncConnected) }

func (c *Client) reportProgress(state string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.streamDown {
		c.syncPhase.Store(state)
		if state == SyncConnected {
			c.lastSync.Store(time.Now().UnixMilli())
		}
		c.queue(wireResponse("sync-state", 0, SyncState{State: state}, ""))
	}
}

// markGaps notes where each buffer's history stops before anything newer is
// added to it. A mark stays until its gap has loaded, so a fill that is tried
// again starts from the same place. It also starts a new round of filling.
func (c *Client) markGaps() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gaps == nil {
		c.gaps = map[relay.ID]int64{}
	}
	c.filled = map[relay.ID]bool{}
	for id, b := range c.buffers {
		if _, marked := c.gaps[id]; !marked {
			c.gaps[id] = b.latest
		}
	}
}

func (c *Client) closeGap(id relay.ID) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.gaps, id)
	if c.filled != nil {
		c.filled[id] = true
	}
}

// retryable reports whether asking again could succeed.
func retryable(err error) bool { return err != nil && !fatalStreamError(err) }
