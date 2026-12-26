package core

import (
	"strings"
	"time"
)

// ReadRetryDelay is how long a failed read-marker write waits before retrying.
const ReadRetryDelay = time.Second

// ReadSync is the acknowledgment state for one conversation's synced read
// position: at most one write in flight, only acknowledged writes count as
// synchronized, failures back off briefly, and a new session generation
// (reconnect) starts from scratch.
type ReadSync struct {
	generation              int
	syncedAt, retryAfter    time.Time
	inFlight                bool
	pendingLine, syncedLine string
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
	r.syncedLine = r.pendingLine
	if at.After(r.syncedAt) {
		r.syncedAt = at
	}
}

func (r *ReadSync) InFlight() bool        { return r.inFlight }
func (r *ReadSync) SyncedAt() time.Time   { return r.syncedAt }
func (r *ReadSync) RetryAfter() time.Time { return r.retryAfter }

// BeginBufferRead distinguishes WeeChat lines with identical timestamps.
// Capture the ID at send time so a later line cannot be acknowledged by an
// earlier write. Timestamp-based transports retain their existing semantics.
func (r *ReadSync) BeginBufferRead(generation int, b *Buffer, weeChat bool, now time.Time) bool {
	due := r.Due(generation, b.ReadAt, now)
	line := ""
	if weeChat && b.Unread == 0 && len(b.Entries) > 0 {
		last := b.Entries[len(b.Entries)-1]
		if strings.HasPrefix(last.ID, "relay:") && !last.At.After(b.ReadAt) {
			line = last.ID
		}
	}
	if !due && (line == "" || line == r.syncedLine || r.inFlight || now.Before(r.retryAfter) || b.ReadAt.IsZero()) {
		return false
	}
	r.pendingLine = line
	r.Begin()
	return true
}
