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
	return Line{Cursor: l.Cursor, At: l.At, Text: l.Text, Highlight: l.Highlight, Unread: l.Unread, Mode: l.Mode, Membership: l.Membership}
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
