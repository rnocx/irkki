package core

import (
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"testing"
	"time"
)

func TestWeeChatHotlistAfterMissedLine(t *testing.T) {
	b := &Buffer{}
	now := time.Now()
	b.Add(Entry{ID: "relay:1", At: now})
	b.MarkRead(now)
	b.SetWeeChatHotlist(0, 0, false)
	for range 2 {
		b.SetWeeChatHotlist(2, 1, false)
		if b.Unread != 2 || b.Highlights != 1 || !b.NeedsRelayLines() {
			t.Fatal(b.Describe())
		}
	}
	b.MarkRead(now)
	b.SetWeeChatHotlist(2, 1, false)
	if b.Unread != 0 {
		t.Fatal("stale poll resurrected badge")
	}
	b.SetWeeChatHotlist(10, 1, true)
	if b.Unread != 10 {
		t.Fatal("metadata snapshot lost activity")
	}
}
func TestWeeChatMergedCache(t *testing.T) {
	var c TranscriptCache
	a, b := &Buffer{Name: "a"}, &Buffer{Name: "b"}
	a.Add(Entry{Text: "before"})
	b.Add(Entry{Text: "peer"})
	parts := []TranscriptPart{{"b", b}, {"a", a}}
	view := c.Merge(a, parts)
	if len(view.Entries) != 2 || view.Entries[0].Text != "before" || view.Entries[1].Text != "peer  [b]" {
		t.Fatal(view.Entries)
	}
	if c.Merge(a, parts) != view {
		t.Fatal("uncached view")
	}
	a.Entries[0].Text = "edited"
	if c.Merge(a, parts) == view {
		t.Fatal("edit missed")
	}
	switched := c.Merge(b, parts)
	if switched.Entries[0].Text != "edited  [a]" || switched.Entries[1].Text != "peer" {
		t.Fatal(switched.Entries)
	}
	if c.Merge(a, parts[:1]) != a {
		t.Fatal("unmerge")
	}
}
func TestWeeChatNativeRoster(t *testing.T) {
	r := irc.NewRoster()
	SetRelayMembers(r, "#go", relay.Group{Nicks: []relay.Nick{{Name: "z", Prefix: "!", Color: "\x1b[31m", Visible: true}, {Name: "hidden"}, {Name: "a", Visible: true}}}, true)
	got := r.Members("#go")
	if len(got) != 2 || got[0].Nick != "z" || got[0].NickColor == "" || got[0].Prefix != "!" {
		t.Fatal(got)
	}
}

type searchSession struct{ relay.Session }

func (searchSession) Fetch(id relay.ID, count int) (relay.Response, error) {
	return relay.Response{Type: "buffer", Body: []byte(`{"id":7,"lines":[{"id":12,"date":"2026-01-01T10:00:00Z","displayed":true,"prefix":"@alice","tags":["nick_alice"],"message":"deploy next"},{"id":13,"date":"2026-01-01T10:00:01Z","displayed":false,"message":"deploy hidden"},{"id":14,"date":"2026-01-01T10:00:02Z","displayed":true,"prefix":"bob","message":"deploy later"}]}`)}, nil
}
func TestWeeChatRemoteSearch(t *testing.T) {
	hits, err := SearchWeeChat(searchSession{}, 7, "libera", "#go", SearchSpec{Text: "DEPLOY", From: "Alice"})
	if err != nil || len(hits) != 1 || hits[0].Record.MsgID != "12" || hits[0].Record.Author != "alice" {
		t.Fatal(hits, err)
	}
	hits, err = SearchWeeChat(searchSession{}, 7, "libera", "#go", SearchSpec{Text: "deploy"})
	if err != nil || len(hits) != 2 || hits[0].Record.MsgID != "14" {
		t.Fatal(hits, err)
	}
}
