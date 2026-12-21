package irc

import (
	"crypto/tls"
	"sync"
	"time"
)

// PingSample records one completed keepalive or a missed reply.
type PingSample struct {
	At     time.Time
	RTT    time.Duration
	Missed bool
}

type pingWindow struct {
	mu      sync.Mutex
	samples []PingSample
}

func (w *pingWindow) add(sample PingSample) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.samples) == 12 {
		copy(w.samples, w.samples[1:])
		w.samples = w.samples[:11]
	}
	w.samples = append(w.samples, sample)
}

// LinkStats contains no IRC payloads, endpoints or credentials.
type LinkStats struct {
	Transport    string
	LastReply    time.Time
	Samples      []PingSample
	Capabilities []string
	History      bool
}

func (c *Client) LinkStats() LinkStats {
	if c == nil {
		return LinkStats{}
	}
	d := LinkStats{Transport: "Plain IRC", Capabilities: c.Capabilities(), History: c.HasHistory() || c.HasCapability("znc.in/playback")}
	if conn, ok := c.conn.(*tls.Conn); ok {
		d.Transport = tls.VersionName(conn.ConnectionState().Version)
	}
	if t := c.lastReply.Load(); t != 0 {
		d.LastReply = time.Unix(0, t)
	}
	c.pings.mu.Lock()
	d.Samples = append([]PingSample(nil), c.pings.samples...)
	c.pings.mu.Unlock()
	return d
}
