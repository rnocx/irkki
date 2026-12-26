package relay

import (
	"encoding/json"
	"testing"
	"time"
)

func TestWeeChatHealth(t *testing.T) {
	now := time.Now()
	var h syncHealth
	h.begin(now)
	for _, r := range []Response{{RequestID: "sync", Code: 204}, {RequestID: "hotlist", Type: "hotlist"}, {RequestID: "snapshot", Type: "buffers"}} {
		if err := h.observe(r, now); err != nil {
			t.Fatal(err)
		}
	}
	if h.lastSync != now || !h.started.IsZero() {
		t.Fatal(h)
	}
	if due, err := h.tick(now, true); due || err != nil {
		t.Fatal("idle poll")
	}
	if due, err := h.tick(now, false); !due || err != nil {
		t.Fatal("missing poll")
	}
	if due, err := h.tick(now.Add(5*time.Second), false); due || err != nil {
		t.Fatal("overlapping poll")
	}
	if _, err := h.tick(now.Add(21*time.Second), true); err == nil {
		t.Fatal("stale connection kept alive")
	}
	h.begin(now)
	if h.timeout != "" || !h.lastSync.IsZero() {
		t.Fatal("old state survived reconnect")
	}
	h.observe(Response{RequestID: "hotlist", Type: "hotlist"}, now)
	if _, err := h.tick(now.Add(31*time.Second), false); err == nil {
		t.Fatal("missing snapshot ignored")
	}
	for _, id := range []string{"hotlist", "sync", "snapshot"} {
		if err := h.observe(Response{RequestID: id, Code: 503}, now); err == nil {
			t.Fatal(id)
		}
	}
}

func TestWeeChatHistoryTimeout(t *testing.T) {
	c := &Client{onDemand: true, info: serverInfo{API: 0x0600}}
	var w Windows
	w.Reset(c, []Buffer{{ID: 7}})
	var sent []request
	w.send = func(r request) { sent = append(sent, r) }
	w.Queue(7, SelectedWindow)
	if w.Expire(time.Now().Add(21*time.Second)) != 0 || len(sent) != 2 {
		t.Fatal(sent)
	}
	if _, ok := w.Accept(Response{RequestID: sent[0].ID, Type: "buffer", Body: json.RawMessage(`{"id":7}`)}); ok {
		t.Fatal("stale reply accepted")
	}
	if w.Expire(time.Now().Add(25*time.Second)) != 1 || !w.Deferred(7) || w.Pending() != 0 {
		t.Fatal("timed out buffer acknowledged")
	}
	w.Queue(7, SelectedWindow)
	if len(sent) != 2 || c.failed.Load() != 2 {
		t.Fatal("unbounded retry")
	}
	w.Retry(7)
	w.Queue(7, SelectedWindow)
	if len(sent) != 3 {
		t.Fatal("manual retry blocked")
	}
}
