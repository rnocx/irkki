package ui

import (
	"container/list"
	"testing"
)

func TestTranscriptReusesRowsWithoutLeakingBuffersOrSelection(t *testing.T) {
	v := featureView(t)
	v.target = "#one"
	line := chatLine{ID: 1, Author: "alice", Text: "hello", Unread: true}
	first := v.cachedMessageRow(line).(*messageBox)
	line.Unread = false
	if row := v.cachedMessageRow(line).(*messageBox); row != first || row.line.Unread {
		t.Fatal("read-state update rebuilt row or left stale state")
	}
	v.target = "#two"
	if v.cachedMessageRow(line) == first {
		t.Fatal("row shared across conversations")
	}
	v.target = "#one"
	first.selectText()
	if v.cachedMessageRow(line) == first {
		t.Fatal("temporary selection reused")
	}
	v.forgetCachedBuffer("#one")
	for key := range v.rowCache.rows {
		if key.buffer == "#one" {
			t.Fatal("closed buffer retained")
		}
	}
	line.Text = "edited"
	before := v.cachedMessageRow(line)
	line.Text = "edited again"
	if v.cachedMessageRow(line) == before {
		t.Fatal("edited message reused stale row")
	}
}

func TestImagePreviewRecognizesJirafeauDirectLinks(t *testing.T) {
	for raw, want := range map[string]bool{
		"https://files.example/f.php?h=abc&p=1#Screen%20shot.PNG": true,
		"https://files.example/f.php?h=abc#image.png":             false,
		"https://files.example/f.php?h=abc&p=1#notes.txt":         false,
		"https://files.example/photo.webp?key=value":              true,
	} {
		if isImageURL(raw) != want {
			t.Fatal(raw)
		}
	}
}

func TestServerRowsHaveNoUnreadBadge(t *testing.T) {
	v := featureView(t)
	v.counts.Set("Server", 25, 2)
	row := newSidebarItem()
	row.set(sidebarEntry{view: v, buffer: "Server"})
	if row.badgeBox.Visible() {
		t.Fatal("server unread badge visible")
	}
	for _, name := range []string{"#channel", "friend"} {
		v.counts.Set(name, 3, 0)
		row.set(sidebarEntry{view: v, buffer: name})
		if !row.badgeBox.Visible() || row.badge.Text != "3" {
			t.Fatal("conversation badge missing", name)
		}
	}
}

func TestTranscriptCacheEvictsOlderRows(t *testing.T) {
	cache := &messageRowCache{rows: map[messageRowKey]*list.Element{}, order: list.New()}
	for i := 1; i <= maxCachedTranscriptRows+2; i++ {
		cache.remember(messageRowKey{id: uint64(i)}, &messageBox{})
	}
	if len(cache.rows) != maxCachedTranscriptRows || cache.order.Len() != maxCachedTranscriptRows {
		t.Fatal("transcript cache grew without its bound")
	}
	if cache.rows[messageRowKey{id: 1}] != nil || cache.rows[messageRowKey{id: 2}] != nil || cache.rows[messageRowKey{id: uint64(maxCachedTranscriptRows + 2)}] == nil {
		t.Fatal("evicted wrong rows")
	}
}
