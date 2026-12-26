package relay

import (
	"encoding/json"
	"fmt"
)

// FetchPart requests just the changed data on recent WeeChat versions. Older
// relays and other backends retain their own Fetch implementation.
func FetchPart(s Session, id ID, count int) (Response, error) {
	c, ok := s.(*Client)
	if !ok || c.serverInfo().API < 0x0600 {
		return s.Fetch(id, count)
	}
	return fetchPart(s, id, count)
}

func fetchPart(s Session, id ID, count int) (Response, error) {
	path := "GET /api/buffers/" + id.String()
	if count > 0 {
		path += fmt.Sprintf("/lines?lines=-%d&colors=ansi", min(1000, count))
	} else {
		path += "/nicks?colors=ansi"
	}
	r, err := s.Request(path, nil)
	if err == nil {
		r.BufferID = id
	}
	return r, err
}

// MergePart uses the current binding, so a delayed history response cannot
// undo a more recent topic, nickname or roster change.
func MergePart(r Response, b Buffer) (Buffer, error) {
	switch r.Type {
	case "lines", "nick_group":
		if b.ID <= 0 || b.ID != r.BufferID {
			return Buffer{}, fmt.Errorf("relay buffer changed")
		}
		b.Lines = nil
		if r.Type == "lines" {
			b.Root = Group{}
			err := json.Unmarshal(r.Body, &b.Lines)
			return b, err
		}
		b.Root = Group{}
		err := json.Unmarshal(r.Body, &b.Root)
		return b, err
	case "buffer":
		var full Buffer
		err := json.Unmarshal(r.Body, &full)
		return full, err
	default:
		return Buffer{}, fmt.Errorf("unexpected relay buffer reply %q", r.Type)
	}
}

// HotlistLines reads a fresh window even when the local scrollback is full.
// Never apply metadata from an older full-buffer response to a live binding.
func HotlistLines(s Session, id ID) ([]Line, error) {
	r, err := FetchPart(s, id, 1000)
	if err != nil {
		return nil, err
	}
	b, err := MergePart(r, Buffer{ID: id})
	if err != nil {
		return nil, err
	}
	if b.ID != id || b.Lines == nil {
		return nil, fmt.Errorf("missing history for WeeChat buffer %s", id)
	}
	return b.Lines, nil
}

// HotlistCounts keeps the channel badge consistent with live chat. WeeChat's
// first bucket is low-priority activity (e.g. joins/parts), which can be
// hidden in the transcript. Other buffer types and backends keep all counts.
func HotlistCounts(counts []int, weeChatChannel bool) (unread, highlights int) {
	for level, count := range counts {
		if level == 0 && weeChatChannel {
			continue
		}
		unread += max(0, count)
		if level == 3 {
			highlights = max(0, count)
		}
	}
	return
}
