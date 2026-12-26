package core

import (
	"errors"
	"testing"
	"time"
)

func TestReadSyncLifecycle(t *testing.T) {
	now := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	at := now.Add(-time.Minute)
	var r ReadSync
	if r.Due(1, time.Time{}, now) {
		t.Fatal("zero read position is never due")
	}
	if !r.Due(1, at, now) {
		t.Fatal("new position should be due")
	}
	r.Begin()
	if r.Due(1, at.Add(time.Second), now) {
		t.Fatal("second write while one is in flight")
	}
	r.Done(at, now, errors.New("boom"))
	if r.InFlight() || !r.SyncedAt().IsZero() || r.Due(1, at, now.Add(500*time.Millisecond)) {
		t.Fatal("failure must not acknowledge and must back off")
	}
	if !r.Due(1, at, now.Add(ReadRetryDelay)) {
		t.Fatal("retry after the cooldown")
	}
	r.Begin()
	r.Done(at, now, nil)
	if !r.SyncedAt().Equal(at) || !r.RetryAfter().IsZero() || r.Due(1, at, now) {
		t.Fatal("acknowledged position is not due again")
	}
	if !r.Due(1, at.Add(time.Second), now) {
		t.Fatal("a newer position is due")
	}
	r.Done(at.Add(-time.Hour), now, nil)
	if !r.SyncedAt().Equal(at) {
		t.Fatal("synchronized position moved backwards")
	}
	if !r.Due(2, at, now) || !r.SyncedAt().IsZero() {
		t.Fatal("a reconnect starts a fresh state")
	}
}

func TestWeeChatReadsWithIdenticalTimestamps(t *testing.T) {
	now := time.Now()
	b := &Buffer{ReadAt: now, Entries: []Entry{{ID: "relay:7:1", At: now}}}
	var r ReadSync
	if !r.BeginBufferRead(1, b, true, now) {
		t.Fatal("first read suppressed")
	}
	b.Entries = append(b.Entries, Entry{ID: "relay:7:2", At: now})
	if r.BeginBufferRead(1, b, true, now) {
		t.Fatal("overlapping read")
	}
	r.Done(now, now, nil)
	if !r.BeginBufferRead(1, b, true, now) {
		t.Fatal("different line suppressed")
	}
	r.Done(now, now, nil)
	if r.BeginBufferRead(1, b, true, now) {
		t.Fatal("duplicate read")
	}
}
