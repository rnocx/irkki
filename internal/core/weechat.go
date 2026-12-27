package core

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/relay"
)

type WeeChatPreferences struct {
	StructuredFSet  bool `toml:"structured_fset,omitempty"`
	LocalCompletion bool `toml:"local_completion,omitempty"`
	LocalReads      bool `toml:"local_reads,omitempty"`
	SeparateBuffers bool `toml:"separate_buffers,omitempty"`
	FollowClock     bool `toml:"follow_clock,omitempty"`
	FollowOrder     bool `toml:"follow_order,omitempty"`
	FollowHidden    bool `toml:"follow_hidden,omitempty"`
	RemoteKeywords  bool `toml:"remote_keywords,omitempty"`
	LocalAlerts     bool `toml:"local_alerts,omitempty"`
}

type WeeChatToggle struct {
	Label string
	Value *bool
}

func (p *WeeChatPreferences) Toggles() []WeeChatToggle {
	return []WeeChatToggle{
		{"Use only Irkki completion", &p.LocalCompletion},
		{"Keep read state local", &p.LocalReads},
		{"Show merged buffers separately", &p.SeparateBuffers},
		{"Follow WeeChat clock format (API 0.7+)", &p.FollowClock},
		{"Follow WeeChat buffer order", &p.FollowOrder},
		{"Hide buffers hidden in WeeChat", &p.FollowHidden},
		{"Use WeeChat highlights without extra local keywords", &p.RemoteKeywords},
		{"Ignore WeeChat notification limits", &p.LocalAlerts},
		{"Terminal: temporarily change WeeChat FSet formatting", &p.StructuredFSet},
	}
}
func (p WeeChatPreferences) AllowsAlert(b relay.Buffer, highlight bool) bool {
	return p.LocalAlerts || b.Notify != "none" && (b.Notify != "highlight" || highlight)
}
func SaveWeeChatPreferences(id string, prev, next WeeChatPreferences) error {
	return UpdateConfig(func(cfg *Config) error {
		for i := range cfg.Profiles {
			p := &cfg.Profiles[i]
			if p.ID == id && IsWeeChatBackend(p.Backend) {
				if p.WeeChat != prev && p.WeeChat != next {
					return errors.New("profile changed elsewhere, reload before saving")
				}
				p.WeeChat = next
				return nil
			}
		}
		return errors.New("save the WeeChat profile first")
	})
}

// MarkRelayRead uses line IDs because multiple lines can share one timestamp.
// A filtered line may be the marker. Never advance the persisted timestamp
// through another unread line in the same second.
func (b *Buffer) MarkRelayRead(prefix string, last relay.ID) bool {
	if last < 0 {
		return false
	}
	var at time.Time
	for i := range b.Entries {
		e := &b.Entries[i]
		raw, ok := strings.CutPrefix(e.ID, prefix)
		if !ok {
			continue
		}
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id < 0 || relay.ID(id) > last {
			continue
		}
		e.Unread = false
		if e.At.After(at) {
			at = e.At
		}
	}
	if at.IsZero() {
		return false
	}
	for _, e := range b.Entries {
		if e.Unread && !e.At.After(at) {
			at = e.At.Add(-time.Nanosecond)
		}
	}
	if at.After(b.ReadAt) {
		b.ReadAt = at
	}
	b.extraUnread, b.extraHighlights = 0, 0
	b.recount()
	return true
}

type TranscriptPart struct {
	Label  string
	Buffer *Buffer
}

// MergeTranscript builds a display-only copy. Each original buffer owns its
// history, read position and outgoing target.
func MergeTranscript(base *Buffer, parts []TranscriptPart) *Buffer {
	if len(parts) < 2 || !slices.ContainsFunc(parts, func(p TranscriptPart) bool { return p.Buffer == base }) {
		return base
	}
	slices.SortFunc(parts, func(a, b TranscriptPart) int { return strings.Compare(a.Label, b.Label) })
	view := &Buffer{Name: base.Name, Topic: base.Topic, ReadAt: base.ReadAt}
	for _, part := range parts {
		view.Dropped += part.Buffer.Dropped
		for _, e := range part.Buffer.Entries {
			if part.Buffer != base {
				e.Text += "  [" + part.Label + "]"
				e.ID = "merged:" + part.Label + ":" + e.ID
			}
			view.Entries = append(view.Entries, e)
		}
	}
	slices.SortStableFunc(view.Entries, func(a, b Entry) int { return a.At.Compare(b.At) })
	return view
}

func (p WeeChatPreferences) Silences(line relay.Line) bool {
	return !p.LocalAlerts && (line.NotifyLevel != nil && *line.NotifyLevel < 0 || slices.Contains(line.Tags, "notify_none"))
}

// TranscriptCache retains only the last merged view. Compare entries too,
// since edits and filter changes can leave both length and last ID unchanged.
type TranscriptCache struct {
	base, view *Buffer
	parts      []TranscriptPart
	entries    [][]Entry
}

func (c *TranscriptCache) Merge(base *Buffer, parts []TranscriptPart) *Buffer {
	if len(parts) < 2 {
		*c = TranscriptCache{}
		return base
	}
	slices.SortFunc(parts, func(a, b TranscriptPart) int { return strings.Compare(a.Label, b.Label) })
	if c.base == base && c.view.Name == base.Name && c.view.Topic == base.Topic && c.view.ReadAt == base.ReadAt && slices.Equal(c.parts, parts) {
		match := true
		dropped := 0
		for i, p := range parts {
			dropped += p.Buffer.Dropped
			if !slices.Equal(c.entries[i], p.Buffer.Entries) {
				match = false
				break
			}
		}
		if match && dropped == c.view.Dropped {
			return c.view
		}
	}
	*c = TranscriptCache{base: base, view: MergeTranscript(base, parts), parts: slices.Clone(parts)}
	for _, p := range parts {
		c.entries = append(c.entries, slices.Clone(p.Buffer.Entries))
	}
	return c.view
}
