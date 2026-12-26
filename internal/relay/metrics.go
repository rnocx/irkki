package relay

import "time"

type Ping struct {
	At  time.Time
	RTT time.Duration
}
type Metrics struct {
	LastSync                        time.Time
	Syncing, Polling                bool
	Pending                         int
	Failed                          uint64
	Hotlist, ReadAccepted, Verified int64
	Samples                         []Ping
}

func (c *Client) recordPing(start time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.samples = append(c.samples, Ping{start, time.Since(start)})
	if len(c.samples) > 60 {
		c.samples = c.samples[1:]
	}
}
func Statistics(s Session) (Metrics, bool) {
	c, ok := s.(*Client)
	if !ok {
		return Metrics{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return Metrics{LastSync: c.health.lastSync, Syncing: !c.health.started.IsZero() || c.upgrading.Load(), Polling: !c.health.poll.IsZero(), Pending: len(c.pending), Failed: c.failed.Load(), Hotlist: c.lastHotlist.Load(), ReadAccepted: c.lastRead.Load(), Verified: c.verified.Load(), Samples: append([]Ping(nil), c.samples...)}, true
}
