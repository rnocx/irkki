package relayapi

import (
	"encoding/json"
	"slices"
)

// Delivery carries the guest's one-shot replay outside the delta base. A
// missing map key means normal window overlap. A nil slice signals a gap.
// An empty (non-nil) slice means the two windows were exactly adjacent.
type Delivery struct {
	State
	Replay map[uint64][]Line `json:"replay,omitempty"`
}

const maxReplayLines = 1000

// Cursor values are opaque. Filtered lines and unrelated channels can
// consume intervening IDs, so only an exact match establishes continuity.
func discontinuities(prev, next State) map[uint64]Buffer {
	if prev.Epoch != next.Epoch || len(prev.Buffers) == 0 {
		return nil
	}
	old := make(map[uint64]Buffer, len(prev.Buffers))
	for _, b := range prev.Buffers {
		old[b.ID] = b
	}
	var missing map[uint64]Buffer
	for _, b := range next.Buffers {
		p, ok := old[b.ID]
		if !ok || p.Private || b.Private || !b.HasOlder || len(b.Lines) == 0 ||
			p.Target != b.Target || p.Network != b.Network || p.Group != b.Group || p.Name != b.Name || p.Server != b.Server {
			continue
		}
		if len(p.Lines) > 0 {
			tail := p.Lines[len(p.Lines)-1].Cursor
			if tail == 0 || slices.ContainsFunc(b.Lines, func(l Line) bool { return l.Cursor == tail }) {
				continue
			}
		}
		if missing == nil {
			missing = make(map[uint64]Buffer)
		}
		missing[b.ID] = p
	}
	return missing
}

func validReplay(old, now Buffer, lines []Line) bool {
	if lines == nil || len(lines) > maxReplayLines {
		return false
	}
	seen := make(map[uint64]bool, len(old.Lines)+len(now.Lines)+len(lines))
	for _, window := range [][]Line{old.Lines, now.Lines, lines} {
		for _, l := range window {
			if l.Cursor == 0 || seen[l.Cursor] {
				return false
			}
			seen[l.Cursor] = true
		}
	}
	return true
}

func marshalDelivery(prev, next State, replay map[uint64][]Line) ([]byte, error) {
	gaps := discontinuities(prev, next)
	d := Delivery{State: next}
	if len(gaps) > 0 {
		d.Replay = make(map[uint64][]Line, len(gaps))
		budget := maxReplayLines
		for _, b := range next.Buffers {
			if p, ok := gaps[b.ID]; ok {
				lines := replay[b.ID]
				if len(lines) > budget || !validReplay(p, b, lines) {
					lines = nil
				}
				d.Replay[b.ID] = lines
				budget -= len(lines)
			}
		}
	}
	data, err := json.Marshal(d)
	if len(data) > maxSnapshot && len(d.Replay) > 0 {
		// Preserve the bounded live state and signal gaps if it cannot also
		// accommodate the extra lines.
		for id := range d.Replay {
			d.Replay[id] = nil
		}
		return json.Marshal(d)
	}
	return data, err
}
