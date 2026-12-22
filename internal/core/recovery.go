package core

import "time"

// Recovery tracks one interruption. Keys are network-folded buffer names.
// Frontends keep their own cursor and scroll positions.
type Recovery struct {
	Lost, RetryAt time.Time
	Active        bool
	RetryPaused   bool
	Targets       map[string]*RecoveryTarget
}

type RecoveryTarget struct {
	Name             string
	Since            time.Time
	Waiting, Missing bool
	Count            int
	First            Entry
}

func (r *Recovery) Begin(now time.Time) {
	if !r.Active {
		*r = Recovery{Lost: now, Active: true, Targets: make(map[string]*RecoveryTarget)}
	}
	r.RetryAt = time.Time{}
}

// Track keeps the last known timestamp so older backlog is not reported as
// recovered just because the server returned a page of recent history.
func (r *Recovery) Track(key string, b *Buffer) {
	if r.Targets[key] != nil {
		return
	}
	t := &RecoveryTarget{Name: b.Name, Since: r.Lost}
	if size := len(b.Entries); size > 0 {
		t.Since = b.Entries[size-1].At
	}
	r.TrackSince(key, t.Name, t.Since)
}

// TrackSince registers the last cached timestamp for a frontend-owned buffer.
func (r *Recovery) TrackSince(key, name string, since time.Time) {
	if r.Targets[key] == nil {
		r.Targets[key] = &RecoveryTarget{Name: name, Since: since}
	}
}

func (t *RecoveryTarget) Finish(before, after []Entry, fullPage bool) {
	t.Waiting = false
	// Only lines from the outage on can count as recovered, so older ones need
	// not be remembered (a buffer can hold 100,000 lines).
	seen := make(map[Entry]bool)
	for _, e := range before {
		if !e.At.Before(t.Since) {
			seen[e] = true
		}
	}
	for _, e := range after {
		if seen[e] || e.At.Before(t.Since) {
			continue
		}
		if t.Count == 0 {
			t.First = e
		}
		t.Count++
	}
	t.Missing = fullPage && t.Count >= 100
}

func (r *Recovery) Summary() (count, buffers, waiting, missing int) {
	for _, t := range r.Targets {
		count += t.Count
		if t.Count > 0 {
			buffers++
		}
		if t.Waiting {
			waiting++
		}
		if t.Missing {
			missing++
		}
	}
	return
}
