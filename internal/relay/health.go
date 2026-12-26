package relay

import (
	"errors"
	"fmt"
	"time"
)

// syncHealth tracks the uncorrelated subscription and hotlist requests.
// All access on a live Client is protected by Client.mu.
type syncHealth struct {
	started, poll, lastSync time.Time
	snapshot, subscribed    bool
	timeout                 string
}

func (h *syncHealth) begin(now time.Time) {
	*h = syncHealth{started: now, poll: now}
}
func (h *syncHealth) observe(r Response, now time.Time) error {
	switch r.RequestID {
	case "snapshot":
		if r.Code >= 400 || r.Type != "buffers" {
			return fmt.Errorf("WeeChat buffer snapshot failed (%d)", r.Code)
		}
		h.snapshot = true
	case "sync":
		if r.Code >= 400 {
			return fmt.Errorf("WeeChat subscription failed (%d)", r.Code)
		}
		h.subscribed = true
	case "hotlist":
		if r.Code >= 400 || r.Type != "hotlist" {
			return fmt.Errorf("WeeChat hotlist failed (%d)", r.Code)
		}
		h.poll = time.Time{}
	default:
		return nil
	}
	if !h.started.IsZero() && h.snapshot && h.subscribed && h.poll.IsZero() {
		h.lastSync = now
		h.started = time.Time{}
	}
	return nil
}
func (h *syncHealth) tick(now time.Time, idle bool) (bool, error) {
	switch {
	case !h.started.IsZero() && now.Sub(h.started) >= 30*time.Second:
		h.timeout = "WeeChat initial synchronization timed out"
	case !h.poll.IsZero() && now.Sub(h.poll) >= 20*time.Second:
		h.timeout = "WeeChat hotlist timed out"
	case !h.poll.IsZero() || idle:
		return false, nil
	default:
		h.poll = now
		return true, nil
	}
	return false, errors.New(h.timeout)
}
