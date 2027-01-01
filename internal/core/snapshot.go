package core

import (
	"slices"
	"time"
)

// SavedBuffer is a buffer as it is handed to the process that takes over from
// this one.
type SavedBuffer struct {
	Name, Topic        string
	ReadAt             time.Time
	Unread, Highlights int
	Entries            []Entry
}

// Save copies what is on a buffer. Relay cursors belong to this process and are
// left out.
func (b *Buffer) Save() SavedBuffer {
	return SavedBuffer{Name: b.Name, Topic: b.Topic, ReadAt: b.ReadAt, Unread: b.Unread, Highlights: b.Highlights, Entries: slices.Clone(b.Entries)}
}

// Load puts a saved buffer back. The lines are not new, so nothing is alerted
// or logged again, and lines that arrived since stay after them.
func (s *State) Load(saved SavedBuffer) *Buffer {
	b := s.Buffer(saved.Name)
	entries := slices.Clone(saved.Entries)
	for i := range entries {
		entries[i].Live = false
	}
	b.Entries = append(entries, b.Entries...)
	b.Lines = b.Lines[:0]
	for _, e := range b.Entries {
		b.Lines = append(b.Lines, e.Text)
	}
	b.ids, b.idsN = nil, 0
	b.Topic, b.ReadAt = saved.Topic, saved.ReadAt
	b.Unread, b.Highlights = b.Unread+saved.Unread, b.Highlights+saved.Highlights
	b.trim()
	return b
}
