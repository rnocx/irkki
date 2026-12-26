package core

import (
	"github.com/rnocx/irkki/internal/relay"
	"testing"
	"time"
)

func TestWeeChatReadBoundary(t *testing.T) {
	b := NewState("me").Buffer("#go")
	at := time.Unix(100, 0)
	b.Add(Entry{ID: "relay:7:0", At: at, Unread: true})
	b.Add(Entry{ID: "relay:7:2", At: at, Unread: true, Highlight: true})
	if !b.MarkRelayRead("relay:7:", 1) || b.Unread != 1 || b.Highlights != 1 || !b.ReadAt.Before(at) {
		t.Fatal(b)
	}
	if b.MarkRelayRead("relay:7:", -1) || b.Unread != 1 {
		t.Fatal(b)
	}
	b.MarkRelayRead("relay:7:", 2)
	if b.Unread != 0 || !b.ReadAt.Equal(at) {
		t.Fatal(b)
	}
}
func TestWeeChatPrefs(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("AppData", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	prev := WeeChatPreferences{}
	next := WeeChatPreferences{LocalReads: true, FollowOrder: true, FollowHidden: true}
	if err := SaveProfiles([]Profile{{ID: "wc", Backend: "weechat", Name: "Remote", Address: "wss://localhost/api"}}); err != nil {
		t.Fatal(err)
	}
	if err := SaveWeeChatPreferences("wc", prev, next); err != nil {
		t.Fatal(err)
	}
	p, err := LoadProfiles()
	if err != nil || len(p) != 1 || p[0].WeeChat != next {
		t.Fatal(p, err)
	}
	if err := SaveWeeChatPreferences("wc", prev, prev); err == nil {
		t.Fatal("overwrote concurrent edit")
	}
	if next.AllowsAlert(relay.Buffer{Notify: "none"}, true) || next.AllowsAlert(relay.Buffer{Notify: "highlight"}, false) {
		t.Fatal("ignored WeeChat notify")
	}
}

func TestWeeChatNotificationLimits(t *testing.T) {
	s := NewState("me")
	called := 0
	s.OnAlert = func(string, Entry) { called++ }
	b := s.Buffer("#go")
	level := -1
	p := WeeChatPreferences{}
	line := relay.Line{NotifyLevel: &level}
	b.Add(Entry{Text: "quiet", Unread: true, Highlight: true, SuppressAlert: p.Silences(line)})
	if called != 0 || b.Highlights != 1 {
		t.Fatal(called, b.Highlights)
	}
	p.LocalAlerts = true
	b.Add(Entry{Text: "normal", Unread: true, Highlight: true, SuppressAlert: p.Silences(line)})
	if called != 1 {
		t.Fatal(called)
	}
}

func TestWeeChatHotlistMerge(t *testing.T) {
	s := NewState("me")
	s.OnAlert = func(string, Entry) { t.Error("replayed alert") }
	b := s.Buffer("#test")
	b.SetHotlist(2, 1)
	b.Add(Entry{ID: "relay:3", Text: "live", At: time.Unix(3, 0), Unread: true, Live: true})
	render := func(l relay.Line) Entry {
		return Entry{ID: "relay:" + l.ID.String(), At: time.Unix(int64(l.ID), 0), Text: l.Message, Unread: true, Highlight: l.Highlight}
	}
	if b.MergeHotlistLines([]relay.Line{{ID: 1}}, render) || b.Unread != 3 {
		t.Fatal("hidden lines consumed the badge")
	}
	lines := []relay.Line{{ID: 1, Displayed: true}, {ID: 2, Displayed: true, Highlight: true}, {ID: 3, Displayed: true, Message: "duplicate"}}
	if !b.MergeHotlistLines(lines, render) || b.NeedsRelayLines() || len(b.Entries) != 3 || b.Entries[2].Text != "live" || b.Unread != 3 || b.Highlights != 1 {
		t.Fatal(b)
	}
}
