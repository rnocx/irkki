package relayapi

import (
	"errors"
	"slices"
)

const updatesHeader = "X-Irkki-Updates"
const updatesVersion = "delta-v1"

// A delta is relative to the last snapshot sent on this socket. Revisions
// may skip. The order list also describes removals when membership changes.
type delta struct {
	Base    uint64     `json:"base"`
	Order   []uint64   `json:"order,omitempty"`
	Empty   bool       `json:"empty,omitempty"`
	Replace []Buffer   `json:"replace,omitempty"`
	Lines   []lineEdit `json:"lines,omitempty"`
}
type lineEdit struct {
	ReadTarget *uint64 `json:"read_target,omitempty"`
	ID         uint64  `json:"id"`
	Drop       int     `json:"drop,omitempty"`
	Append     []Line  `json:"append,omitempty"`
	Typing     *string `json:"typing,omitempty"`
}

func sameMetadata(a, b Buffer) bool {
	return a.Private == b.Private && a.Status == b.Status && a.Host == b.Host && a.Network == b.Network && a.Group == b.Group && a.ID == b.ID && a.Target == b.Target && a.Close == b.Close &&
		a.HasOlder == b.HasOlder && a.Server == b.Server && a.Name == b.Name && a.Nick == b.Nick && a.Topic == b.Topic && slices.Equal(a.Members, b.Members)
}

func changes(prev, next State) delta {
	d := delta{Base: prev.Revision}
	old := make(map[uint64]Buffer, len(prev.Buffers))
	for _, b := range prev.Buffers {
		old[b.ID] = b
	}
	reordered := len(prev.Buffers) != len(next.Buffers)
	for i, b := range next.Buffers {
		reordered = reordered || prev.Buffers[i].ID != b.ID
		before, ok := old[b.ID]
		if !ok || !sameMetadata(before, b) {
			d.Replace = append(d.Replace, b)
			continue
		}
		if before.ReadTarget == b.ReadTarget && before.Typing == b.Typing && slices.Equal(before.Lines, b.Lines) {
			continue
		}
		// Keep the longest exact suffix still present in the new 100-line window.
		// A changed line (including read state) can replace the whole window.
		keep := min(len(before.Lines), len(b.Lines))
		for keep > 0 && !slices.Equal(before.Lines[len(before.Lines)-keep:], b.Lines[:keep]) {
			keep--
		}
		edit := lineEdit{ID: b.ID, Drop: len(before.Lines) - keep, Append: b.Lines[keep:]}
		if before.ReadTarget != b.ReadTarget {
			edit.ReadTarget = &b.ReadTarget
		}
		if before.Typing != b.Typing {
			edit.Typing = &b.Typing
		}
		d.Lines = append(d.Lines, edit)
	}
	if reordered {
		d.Empty = len(next.Buffers) == 0
		for _, b := range next.Buffers {
			d.Order = append(d.Order, b.ID)
		}
	}
	return d
}

var errDelta = errors.New("invalid Irkki relay update")

func (d delta) apply(prev State, revision uint64) (State, error) {
	if d.Base != prev.Revision || revision <= d.Base {
		return State{}, errDelta
	}
	rows := make(map[uint64]Buffer, len(prev.Buffers))
	order := d.Order
	for _, b := range prev.Buffers {
		rows[b.ID] = b
		if d.Order == nil && !d.Empty {
			order = append(order, b.ID)
		}
	}
	changed := map[uint64]bool{}
	for _, b := range d.Replace {
		if changed[b.ID] {
			return State{}, errDelta
		}
		changed[b.ID] = true
		rows[b.ID] = b
	}
	for _, edit := range d.Lines {
		b, ok := rows[edit.ID]
		if !ok || changed[edit.ID] || edit.Drop < 0 || edit.Drop > len(b.Lines) || len(b.Lines)-edit.Drop+len(edit.Append) > 100 {
			return State{}, errDelta
		}
		changed[edit.ID] = true
		if edit.ReadTarget != nil {
			b.ReadTarget = *edit.ReadTarget
		}
		if edit.Typing != nil {
			b.Typing = *edit.Typing
		}
		b.Lines = slices.Concat(b.Lines[edit.Drop:], edit.Append)
		rows[b.ID] = b
	}
	next := State{Epoch: prev.Epoch, Revision: revision, Buffers: []Buffer{}}
	for _, id := range order {
		b, ok := rows[id]
		if !ok || d.Empty {
			return State{}, errDelta
		}
		next.Buffers = append(next.Buffers, b)
		delete(rows, id)
		delete(changed, id)
	}
	if len(changed) != 0 {
		return State{}, errDelta
	}
	return next, nil
}
