package tui

import (
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"strings"
	"testing"
	"time"
)

func TestReconcilePendingEchoesFIFOAndAuthoritativeID(t *testing.T) {
	a := newApp()
	t.Cleanup(a.cancel)
	n := &network{state: core.NewState("me")}
	n.state.Buffer("#go")
	first := a.queuePending(n, "#go", "same", false)
	second := a.queuePending(n, "#go", "same", false)
	n.state.Buffer("#go").Add(core.Entry{ID: first, Text: "<me> same", At: time.Now(), Live: true})
	n.state.Buffer("#go").Add(core.Entry{ID: second, Text: "<me> same", At: time.Now().Add(time.Millisecond), Live: true})

	at := time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)
	m := irc.Message{Prefix: "me!u@h", Command: "PRIVMSG", Params: []string{"#go", "same"}, Tags: map[string]string{"msgid": "server-1", "time": at.Format(time.RFC3339Nano)}}
	if !a.reconcilePending(n, m) || len(n.pending["#go"]) != 1 {
		t.Fatal("first matching echo did not consume exactly one FIFO entry")
	}
	entries := n.state.Buffer("#go").Entries
	found := false
	for _, entry := range entries {
		if entry.ID == "server-1" && entry.Text == "<me> same" {
			found = true
		}
	}
	if !found {
		t.Fatalf("first entry was not replaced authoritatively: %#v", entries)
	}
	if n.pending["#go"][0].lineID != second {
		t.Fatal("duplicate message did not remain as the second pending entry")
	}
}

func TestReconcilePendingActionAndFailureTimeout(t *testing.T) {
	a := newApp()
	t.Cleanup(a.cancel)
	n := &network{state: core.NewState("me")}
	b := n.state.Buffer("#go")
	line := a.queuePending(n, "#go", "waves", true)
	b.Add(core.Entry{ID: line, Text: "* me waves", At: time.Now(), Live: true})
	m := irc.Message{Prefix: "me!u@h", Command: "PRIVMSG", Params: []string{"#go", "\x01ACTION waves\x01"}, Tags: map[string]string{"msgid": "action-1"}}
	if !a.reconcilePending(n, m) || len(n.pending["#go"]) != 0 {
		t.Fatal("action echo was not reconciled")
	}
	if b.Entries[0].ID != "action-1" || b.Entries[0].Text != "* me waves" {
		t.Fatalf("action was not replaced: %#v", b.Entries)
	}

	failed := a.queuePending(n, "#go", "nope", false)
	b.Add(core.Entry{ID: failed, Text: "<me> nope", At: time.Now(), Live: true})
	a.failPending(n, "#go", "nope", false)
	if len(n.pending["#go"]) != 0 || b.Entries[1].Text != "<me> nope [failed]" {
		t.Fatalf("failed pending message was not retained and marked: %#v %#v", n.pending, b.Entries)
	}
}

func TestEchoMatchesTrimmedAndTruncated(t *testing.T) {
	long := strings.Repeat("x", 450)
	for _, c := range []struct {
		sent, echo string
		ok         bool
	}{
		{"hi ", "hi", true},
		{long, long[:400], true},
		{"hi", "hello", false},
		{"short text", "short", false},
		{"hi", "", false},
	} {
		if got := echoMatches(c.sent, c.echo); got != c.ok {
			t.Errorf("echoMatches(%.12q, %.12q) = %v", c.sent, c.echo, got)
		}
	}
}
