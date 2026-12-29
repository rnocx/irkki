//go:build !noweb

package tui

import (
	"context"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/webbridge"
)

// SavedView runs on the HTTP goroutine. Resolve the database keys only from
// the current published binding. No database lookup uses a browser-supplied name.
func (v *webView) SavedView(ctx context.Context, network, buffer, target uint64, count int) (webbridge.Snapshot, error) {
	snap, err := v.View(ctx, network, buffer, webbridge.MaxLines)
	if err != nil || count < 1 || count > webbridge.MaxSaved || target == 0 {
		return snap, err
	}
	for _, n := range snap.Networks {
		if n.ID != network {
			continue
		}
		for i := range n.Buffers {
			b := &n.Buffers[i]
			if b.ID != buffer || b.Target != target || b.Private || !b.HasSaved || b.HistoryProfile == "" || b.HistoryKey == "" {
				continue
			}
			var before time.Time
			if len(b.Lines) > 0 {
				before = b.Lines[0].At
			}
			// Include one extra record to decide whether another page exists.
			rows, err := v.store().BeforeContext(ctx, b.HistoryProfile, b.HistoryKey, before, count+1)
			if err != nil {
				b.HistoryError = true
				return snap, ctx.Err()
			}
			// Drop this result if the channel was replaced during disk I/O.
			latest, err := v.View(ctx, network, buffer, 1)
			if err != nil {
				return webbridge.Snapshot{}, err
			}
			now, ok := latest.Lookup(network, buffer)
			if !ok || now.Target != target || now.HistoryKey != b.HistoryKey || now.HistoryProfile != b.HistoryProfile || now.Private {
				return v.View(ctx, network, buffer, webbridge.MaxLines)
			}
			b.HasSaved = len(rows) > count
			if b.HasSaved {
				rows = rows[1:]
			}
			lines := make([]webbridge.Line, 0, len(rows)+len(b.Lines))
			for _, r := range rows {
				if r.Kind != int(core.EventNone) {
					continue
				}
				text := "<" + r.Author + "> " + r.Text
				if r.Action {
					text = "* " + r.Author + " " + r.Text
				}
				lines = append(lines, webbridge.Line{At: r.At, Text: text, Highlight: r.Highlight})
			}
			b.SavedLines = len(lines)
			b.Lines = append(lines, b.Lines...)
			return snap, nil
		}
	}
	return snap, nil
}
