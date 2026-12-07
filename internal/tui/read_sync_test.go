package tui

import (
	"errors"
	"github.com/rnocx/irkki/internal/core"
	"testing"
	"time"
)

func TestReadSyncFailureDoesNotAcknowledgeOrHideNewMessages(t *testing.T) {
	a, n := workflowFixture(t)
	n.generation = 7
	at := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	b := n.state.Buffer("#go")
	b.Add(core.Entry{ID: "seen", Text: "seen", At: at, Unread: true})
	a.markRead(n, b)
	v := a.view(selection{n, b.Name})
	v.Read.Due(7, at, time.Now())
	v.Read.Begin()
	a.readSyncResult(n, b, 7, at, errors.New("temporary failure"))
	if v.Read.InFlight() || !v.Read.SyncedAt().IsZero() || v.Read.RetryAfter().IsZero() {
		t.Fatal("failed write treated as synchronized", v)
	}
	b.Add(core.Entry{ID: "new", Text: "unseen", At: at.Add(time.Second), Unread: true})
	a.readSyncResult(n, b, 6, at, nil)
	if !v.Read.SyncedAt().IsZero() {
		t.Fatal("old session acknowledged current marker")
	}
	a.readSyncResult(n, b, 7, at, nil)
	if !v.Read.SyncedAt().Equal(at) || b.Unread != 1 || !b.ReadAt.Equal(at) {
		t.Fatal("acknowledgment read unseen messages", v, b)
	}
}

func TestReadAcknowledgmentDoesNotRestoreClosedBufferState(t *testing.T) {
	a, n := workflowFixture(t)
	b := n.state.Buffer("#closed")
	n.closed["#closed"] = true
	a.readSyncResult(n, b, n.generation, time.Now(), nil)
	if n.views["#closed"] != nil {
		t.Fatal("late read acknowledgment recreated closed view state")
	}
}
