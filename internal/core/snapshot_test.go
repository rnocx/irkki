package core

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/otr"
)

// What guests may and may not see is decided by these marks, so they have to
// survive a restart, and nothing carried over may alert again.
func TestSavedBufferKeepsItsMarks(t *testing.T) {
	old := NewState("me")
	b := old.Buffer("ann")
	at := time.Now().Add(-time.Minute)
	b.Add(Entry{ID: "1", Text: "<ann> secret", At: at, Lock: otr.LockVerified, Personal: true, Unread: true, Highlight: true, Live: true})
	b.Add(Entry{ID: "2", Text: "notice", At: at.Add(time.Second), Upstream: true, Unread: true})
	data, err := json.Marshal(b.Save())
	if err != nil {
		t.Fatal(err)
	}
	var saved SavedBuffer
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	fresh := NewState("me")
	alerts := 0
	fresh.OnAlert = func(string, Entry) { alerts++ }
	got := fresh.Load(saved)
	first := got.Entries[0]
	if first.Lock != otr.LockVerified || !first.Personal || first.Live || !got.Entries[1].Upstream {
		t.Fatalf("%+v", got.Entries)
	}
	if got.Unread != 2 || got.Highlights != 1 || len(got.Lines) != 2 || alerts != 0 {
		t.Fatal(got.Unread, got.Highlights, got.Lines, alerts)
	}
	if got.Add(Entry{ID: "2", Text: "notice", At: at}) {
		t.Error("a replayed line was added twice")
	}
}
