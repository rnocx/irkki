//go:build !noweb

package relayapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"

	"github.com/rnocx/irkki/internal/webbridge"
)

func projectLine(l webbridge.Line) Line {
	return Line{Cursor: l.Cursor, At: l.At, Text: l.Text, Lock: l.Lock, Playback: l.Playback, Highlight: l.Highlight, Unread: l.Unread, Mode: l.Mode, Membership: l.Membership, MOTD: l.MOTD}
}

func (s *Server) history(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	var q historyRequest
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	d.DisallowUnknownFields()
	if d.Decode(&q) != nil || d.Decode(new(any)) != io.EOF || q.Limit < 1 || q.Limit > HistoryPageSize || q.Network == 0 || q.Buffer == 0 || q.Before == 0 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	// This is the same filtered in-memory feed as live delivery. Never
	// consult the browser's saved history provider or request upstream data.
	snap, err := s.source.View(ctx, q.Network, q.Buffer, webbridge.MaxLines)
	b, ok := s.lookup(snap, q.Network, q.Buffer)
	if err != nil || !ok || q.Epoch != s.epoch || b.Private || b.Target != q.Target {
		w.WriteHeader(http.StatusConflict)
		return
	}
	end := slices.IndexFunc(b.Lines, func(l webbridge.Line) bool { return l.Cursor == q.Before })
	if end < 0 {
		w.WriteHeader(http.StatusConflict)
		return
	}
	start := max(0, end-q.Limit)
	page := HistoryPage{Before: q.Before, HasOlder: start > 0, Lines: make([]Line, 0, end-start)}
	for _, line := range b.Lines[start:end] {
		page.Lines = append(page.Lines, projectLine(line))
	}
	data, err := json.Marshal(page)
	if err != nil || len(data) > maxState || ctx.Err() != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(data)
}

// Bridge disjoint windows using only the currently authorized in-memory
// history. A newer publication may already exist, so anchor both ends.
func (s *Server) replay(ctx context.Context, prev, next State) map[uint64][]Line {
	missing := discontinuities(prev, next)
	if len(missing) == 0 {
		return nil
	}
	result := make(map[uint64][]Line)
	budget := maxReplayLines
	views := 0
	for _, b := range next.Buffers {
		p, ok := missing[b.ID]
		if !ok {
			continue
		}
		// Bound the cost of a stalled socket across many active channels.
		if views >= 16 || budget == 0 || ctx.Err() != nil {
			break
		}
		views++
		snap, err := s.source.View(ctx, b.Network, b.ID, webbridge.MaxLines)
		retained, found := s.lookup(snap, b.Network, b.ID)
		if err != nil || !found || retained.Private || retained.Target != b.Target || retained.Group != b.Group {
			continue
		}
		lines := retained.Lines
		end := slices.IndexFunc(lines, func(l webbridge.Line) bool { return l.Cursor == b.Lines[0].Cursor })
		if end < 0 {
			continue
		}
		start := 0
		if len(p.Lines) > 0 {
			tail := p.Lines[len(p.Lines)-1].Cursor
			start = 1 + slices.IndexFunc(lines[:end], func(l webbridge.Line) bool { return l.Cursor == tail })
			if start == 0 {
				continue
			}
		} else if retained.HasOlder || len(lines) >= webbridge.MaxLines {
			continue
		}
		if end-start > budget {
			continue
		}
		page := make([]Line, end-start)
		for i, l := range lines[start:end] {
			page[i] = projectLine(l)
		}
		result[b.ID] = page
		budget -= len(page)
	}
	return result
}
