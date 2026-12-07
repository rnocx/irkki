package core

import (
	"sync"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/irc"
)

func TestParseSearch(t *testing.T) {
	s, err := ParseSearch("release from:bob in:#Go net:libera notes")
	if err != nil || s.Text != "release notes" || s.From != "bob" || s.In != "#Go" || s.Net != "libera" {
		t.Fatalf("%+v %v", s, err)
	}
	if _, err := ParseSearch("   "); err == nil {
		t.Fatal("empty search should fail")
	}
	if s, err := ParseSearch("from:bob"); err != nil || s.From != "bob" {
		t.Fatalf("author-only search: %+v %v", s, err)
	}
	if s, _ := ParseSearch("http://x.y"); s.Text != "http://x.y" {
		t.Fatalf("a colon in a URL is not a filter: %+v", s)
	}
}

func TestLogAndSearchFoldBufferNames(t *testing.T) {
	isolateConfig(t)
	t.Cleanup(func() {
		CloseHistory()
		historyStore = nil
		historyOnce = sync.Once{}
	})
	roster := irc.NewRoster()
	at := time.Now()
	LogLine("p1", roster, "#Go", "m1", at, "bob", "shipping the release", EventNone, false, false)
	LogLine("p1", roster, "Server", "m2", at, "srv", "server noise", EventNone, false, false)
	LogLine("p1", roster, "#go", "m3", at.Add(time.Second), "amy", "release notes", EventNone, false, true)
	hits, err := RunSearch(SearchSpec{Text: "release", In: "#GO"}, []SearchNet{{ID: "p1", Name: "libera", Roster: roster}})
	if err != nil || len(hits) != 2 || hits[0].Record.Author != "amy" {
		t.Fatalf("%+v %v", hits, err)
	}
	if hits[0].Line() == "" || hits[1].Record.Action {
		t.Fatalf("line rendering: %q", hits[0].Line())
	}
	none, _ := RunSearch(SearchSpec{Text: "noise"}, []SearchNet{{ID: "p1", Name: "libera", Roster: roster}})
	if len(none) != 0 {
		t.Fatalf("Server buffer must not be logged: %+v", none)
	}
}
