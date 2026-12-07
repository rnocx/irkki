package core

import "time"

// ReadRetryDelay is how long a failed read-marker write waits before retrying.
const ReadRetryDelay = time.Second

// ReadSync is the acknowledgment state for one conversation's synced read
// position: at most one write in flight, only acknowledged writes count as
// synchronized, failures back off briefly, and a new session generation
// (reconnect) starts from scratch.
type ReadSync struct {
	generation           int
	syncedAt, retryAfter time.Time
	inFlight             bool
}

// Due reports whether readAt still needs sending in this session generation.
func (r *ReadSync) Due(generation int, readAt, now time.Time) bool {
	if r.generation != generation {
		*r = ReadSync{generation: generation}
	}
	return !readAt.IsZero() && !r.inFlight && readAt.After(r.syncedAt) && !now.Before(r.retryAfter)
}

// Begin records that a write is now in flight.
func (r *ReadSync) Begin() { r.inFlight = true }

// Done records the outcome of the write for position at. Only success advances
// the synchronized position; failure starts the retry cooldown.
func (r *ReadSync) Done(at, now time.Time, err error) {
	r.inFlight = false
	if err != nil {
		r.retryAfter = now.Add(ReadRetryDelay)
		return
	}
	r.retryAfter = time.Time{}
	if at.After(r.syncedAt) {
		r.syncedAt = at
	}
}

func (r *ReadSync) InFlight() bool        { return r.inFlight }
func (r *ReadSync) SyncedAt() time.Time   { return r.syncedAt }
func (r *ReadSync) RetryAfter() time.Time { return r.retryAfter }
