// Package webbridge exposes a scoped view of an existing client session.
package webbridge

import (
	"context"
	"errors"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/rnocx/irkki/internal/appearance"
)

// Session returns the latest snapshot newer than after, waiting if necessary.
// Start at zero and pass the last revision back to subscribe. Revisions may
// skip: each result replaces the entire previous view. IDs are session-local.
type Session interface {
	Snapshot(ctx context.Context, after uint64) (Snapshot, error)
	Revision(ctx context.Context, after uint64) (uint64, error)
	View(ctx context.Context, network, buffer uint64, limit int) (Snapshot, error)
}

const MaxSaved = 2000

type SavedReader interface {
	SavedView(ctx context.Context, network, buffer, target uint64, count int) (Snapshot, error)
}

type HighlightReader interface {
	Highlights(context.Context) (Snapshot, error)
}
type Mention struct {
	Network, Buffer uint64
	Line            Line
}
type Snapshot struct {
	Mentions []Mention `json:",omitempty"`
	Theme    Theme
	Revision uint64
	Networks []Network
}

type Network struct {
	ProfileID  string `json:"-"`
	JoinTarget uint64
	CanQuery   bool
	ID         uint64
	Name       string
	Connected  bool
	Buffers    []Buffer
}

type Buffer struct {
	Typing                 string `json:",omitempty"`
	SavedLines             int    `json:",omitempty"`
	HistoryProfile         string `json:"-"`
	HistoryKey             string `json:"-"`
	HasSaved               bool
	HistoryError           bool `json:",omitempty"`
	Group                  uint64
	Server, Label, OwnNick string
	Muted                  bool
	Private                bool
	Status                 bool `json:"-"` // a network's server buffer, read-only
	Host                   bool `json:"-"` // the host's Irkki window, itself a Status buffer
	ReadTarget             uint64
	UnreadDepth            int // Lines from the oldest retained unread entry through the tail.
	ID                     uint64
	Target                 uint64
	Close                  uint64 `json:"-"` // lets a guest close a buffer it can't write to
	HasOlder               bool
	Name, Topic            string
	Members                []Member
	Unread, Highlights     int
	ReadAt                 time.Time
	Lines                  []Line
}

type Member struct {
	Nick, Prefix string
	Away         bool `json:",omitempty"`
}

type Line struct {
	Cursor     uint64 `json:"-"`
	Membership bool   `json:",omitempty"`
	Lock       string `json:",omitempty"`
	Playback   bool   `json:"-"` // Restored history, which never alerts.
	Mode       bool   `json:",omitempty"`
	MOTD       bool   `json:"-"`
	palette    *appearance.Palette
	At         time.Time
	Text       string
	Highlight  bool
	Unread     bool `json:"-"`
}

// Lookup resolves both IDs together, independently of terminal selection.
func (s Snapshot) Lookup(networkID, bufferID uint64) (Buffer, bool) {
	for _, n := range s.Networks {
		if n.ID == networkID {
			for _, b := range n.Buffers {
				if b.ID == bufferID {
					return b, true
				}
			}
		}
	}
	return Buffer{}, false
}

var ErrClosed = errors.New("web session closed")

// Feed has a single publisher and any number of readers. A shared wakeup
// replaces per-client queues. Readers copy immutable data outside the lock.
type Feed struct {
	mu      sync.Mutex
	current Snapshot
	changed chan struct{}
}

func NewFeed() *Feed { return &Feed{changed: make(chan struct{})} }

// Publish takes ownership of networks and all nested slices.
func (f *Feed) Publish(networks []Network) {
	f.PublishTheme(networks, chatPalette())
}

func (f *Feed) PublishTheme(networks []Network, p appearance.Palette) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.changed == nil {
		return
	}
	f.current = Snapshot{Theme: Theme{p}, Revision: f.current.Revision + 1, Networks: networks}
	close(f.changed)
	f.changed = make(chan struct{})
}

func (f *Feed) Close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.changed != nil {
		close(f.changed)
		f.changed = nil
		f.current = Snapshot{}
	}
}

// Revision lets a stream wait for changes without copying transcripts.
func (f *Feed) Revision(ctx context.Context, after uint64) (uint64, error) {
	s, err := f.wait(ctx, after)
	return s.Revision, err
}

func (f *Feed) Snapshot(ctx context.Context, after uint64) (Snapshot, error) {
	return f.copyView(ctx, after, 100, nil)
}

// View includes the index and only the requested channel's details. A missing
// or stale pair returns the index alone, never another channel's messages.
func (f *Feed) View(ctx context.Context, network, buffer uint64, limit int) (Snapshot, error) {
	return f.copyView(ctx, 0, min(max(limit, 1), MaxLines), func(n, b uint64) bool { return n == network && b == buffer })
}

const MaxLines = 1000

func (f *Feed) copyView(ctx context.Context, after uint64, limit int, include func(uint64, uint64) bool) (Snapshot, error) {
	s, err := f.wait(ctx, after)
	if err != nil {
		return Snapshot{}, err
	}
	return copySnapshot(s, ctx, limit, include)
}

// Highlights only reads the retained browser-visible transcripts. No terminal
// mentions buffer, database query or read cursor is involved.
func (f *Feed) Highlights(ctx context.Context) (Snapshot, error) {
	s, err := f.wait(ctx, 0)
	if err != nil {
		return Snapshot{}, err
	}
	const maxMentions = 200
	for _, n := range s.Networks {
		for _, b := range n.Buffers {
			if err := ctx.Err(); err != nil {
				return Snapshot{}, err
			}
			for _, line := range b.Lines {
				if !line.Highlight {
					continue
				}
				if len(s.Mentions) == maxMentions && line.At.Before(s.Mentions[0].Line.At) {
					continue
				}
				if len(s.Mentions) == maxMentions {
					s.Mentions = slices.Delete(s.Mentions, 0, 1)
				}
				i := sort.Search(len(s.Mentions), func(j int) bool { return s.Mentions[j].Line.At.After(line.At) })
				s.Mentions = slices.Insert(s.Mentions, i, Mention{Network: n.ID, Buffer: b.ID, Line: line})
			}
		}
	}
	return copySnapshot(s, ctx, 0, func(uint64, uint64) bool { return false })
}

func copySnapshot(s Snapshot, ctx context.Context, limit int, include func(uint64, uint64) bool) (Snapshot, error) {
	s.Networks = slices.Clone(s.Networks)
	for i := range s.Networks {
		n := &s.Networks[i]
		n.Buffers = slices.Clone(n.Buffers)
		for j := range n.Buffers {
			b := &n.Buffers[j]
			b.UnreadDepth = 0
			if include != nil && !include(n.ID, b.ID) {
				b.ReadTarget = 0
				b.OwnNick = ""
				b.Lines = nil
				b.Members = nil
				b.Topic = ""
				b.Typing = ""
				continue
			}
			// Relay counters can include entries outside this window and
			// outgoing echoes can follow unread messages. Use actual flags.
			for k, line := range b.Lines {
				if line.Unread {
					b.UnreadDepth = len(b.Lines) - k
					break
				}
			}
			if len(b.Lines) > limit {
				b.HasOlder = true
				b.Lines = b.Lines[len(b.Lines)-limit:]
			}
			b.Lines = slices.Clone(b.Lines)
			b.Members = slices.Clone(b.Members)
		}
	}
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	return s, nil
}

func (f *Feed) wait(ctx context.Context, after uint64) (Snapshot, error) {
	for {
		if err := ctx.Err(); err != nil {
			return Snapshot{}, err
		}
		f.mu.Lock()
		s, changed := f.current, f.changed
		f.mu.Unlock()
		if changed == nil {
			return Snapshot{}, ErrClosed
		}
		if s.Revision > after {
			return s, nil
		}
		select {
		case <-ctx.Done():
			return Snapshot{}, ctx.Err()
		case <-changed:
		}
	}
}
