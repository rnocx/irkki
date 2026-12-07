package injected

import (
	"context"
	"encoding/json"
	"github.com/rnocx/irkki/internal/relay"
	"testing"
	"time"
)

func TestQueuedReadPreservesDisplayedBoundary(t *testing.T) {
	c := &Client{ctx: context.Background(), done: make(chan struct{}), events: make(chan relay.Event, 32), buffers: map[relay.ID]*buffer{}, keys: map[string]relay.ID{}, servers: map[string]json.RawMessage{}, nicks: map[string]string{"net": "me"}, lastseen: map[string]int64{}}
	b := c.open("net", "#go")
	const old int64 = 1700000000000
	add := func(ms int64, text string) {
		raw, _ := json.Marshal(map[string]any{"nick": "alice", "message": text, "timestamp": ms})
		var v map[string]json.RawMessage
		json.Unmarshal(raw, &v)
		c.line(b, v, false)
	}
	add(old, "displayed")
	add(old+1000, "arrived after switching away")
	if err := c.ReadAt(b.wire.ID, time.UnixMilli(old)); err != nil {
		t.Fatal(err)
	}
	if c.lastseen["net:#go"] != old || c.pendingReads[b.wire.ID] != old {
		t.Fatal("queued marker swallowed newer message", c.lastseen, c.pendingReads)
	}
	c.mergeRead(json.RawMessage(`{"lastseen":{"net:#go":1}}`))
	var last []struct {
		Count []int `json:"count"`
	}
	for len(c.events) > 0 {
		response := (<-c.events).Response
		if response.Type == "hotlist" {
			json.Unmarshal(response.Body, &last)
		}
	}
	if len(last) != 1 || last[0].Count[2] != 1 {
		t.Fatal("stale sync lost genuine unread", last)
	}
	if err := c.Read(b.wire.ID); err != nil {
		t.Fatal(err)
	}
	if c.lastseen["net:#go"] != old+1000 {
		t.Fatal("latest message not read")
	}
	c.ReadAt(b.wire.ID, time.UnixMilli(old))
	if c.lastseen["net:#go"] != old+1000 || c.pendingReads[b.wire.ID] != old+1000 {
		t.Fatal("read position moved backward")
	}
}
