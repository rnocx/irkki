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
	// SyncConnected means the connection is up with nothing missing.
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
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for last := now(); ; {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		at := now()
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
	if !up {
		c.queue(wireResponse("sync-state", 0, SyncState{State: SyncReconnecting}, ""))
	}
}

// reportSynced tells the frontend nothing is missing, unless the stream has
// dropped again meanwhile.
func (c *Client) reportSynced() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.streamDown {
		c.queue(wireResponse("sync-state", 0, SyncState{State: SyncConnected}, ""))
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
