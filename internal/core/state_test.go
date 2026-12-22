package core

import (
	"encoding/json"
	"fmt"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/otr"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestBufferFastAppendMatchesRebuild(t *testing.T) {
	var got, want Buffer
	start := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	for i := range 1200 {
		e := Entry{ID: fmt.Sprint(i), Text: fmt.Sprint(i), At: start.Add(time.Duration(i) * time.Second), Unread: i%3 != 0, Highlight: i%5 == 0}
		got.Add(e)
		want.Entries = append(want.Entries, e)
		want.rebuild()
	}
	// History and equal timestamps must retain the same stable order too.
	for _, e := range []Entry{
		{ID: "history", Text: "old", At: start.Add(500 * time.Second), Unread: true},
		{ID: "equal", Text: "same time", At: start.Add(1199 * time.Second), Unread: true, Highlight: true},
	} {
		got.Add(e)
		want.Entries = append(want.Entries, e)
		want.rebuild()
	}
	got.ids, got.idsN = nil, 0 // the duplicate index is a cache, not state
	if !reflect.DeepEqual(got, want) {
		t.Fatal("append changed bounded transcript order or counters")
	}
	if got.Add(got.Entries[0]) {
		t.Fatal("duplicate entry appended")
	}
}

func TestSetCountsPreservesTranscriptAndClearsOldestFirst(t *testing.T) {
	var b Buffer
	start := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	for i := range 1000 {
		b.Add(Entry{ID: fmt.Sprint(i), Text: fmt.Sprint(i), At: start.Add(time.Duration(i) * time.Second), Unread: true, Highlight: i%2 == 0})
	}
	lines := append([]string(nil), b.Lines...)
	b.SetCounts(400, 200)
	if b.Unread != 400 || b.Highlights != 200 {
		t.Fatalf("partial clear = %d/%d", b.Unread, b.Highlights)
	}
	for i, e := range b.Entries {
		if e.Unread != (i >= 600) {
			t.Fatalf("entry %d unread = %t", i, e.Unread)
		}
	}
	b.SetCounts(1200, 700)
	if b.Unread != 1200 || b.Highlights != 700 {
		t.Fatalf("backend extras = %d/%d", b.Unread, b.Highlights)
	}
	b.Add(Entry{At: start.Add(1001 * time.Second), Text: "new", Unread: true, Highlight: true})
	if b.Unread != 1201 || b.Highlights != 701 {
		t.Fatalf("append lost backend extras = %d/%d", b.Unread, b.Highlights)
	}
	b.SetCounts(0, 0)
	if b.Unread != 0 || b.Highlights != 0 {
		t.Fatal("full clear retained counts")
	}
	if !reflect.DeepEqual(b.Lines[:999], lines[1:]) || b.Lines[999] != "new" {
		t.Fatal("count update changed transcript")
	}
}

func BenchmarkBufferSetCounts(b *testing.B) {
	for _, size := range []int{0, 400, 1000} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			buffer := Buffer{Entries: make([]Entry, size)}
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				for i := range buffer.Entries {
					buffer.Entries[i].Unread = true
					buffer.Entries[i].Highlight = i%2 == 0
				}
				buffer.SetCounts(0, 0)
			}
		})
	}
}

func TestStateRegistrationRosterAndBoundedTranscript(t *testing.T) {
	s := NewState("me")
	for _, raw := range []string{":me JOIN #go", ":s 353 me = #go :~@owner &@admin me", ":s 366 me #go :end", ":owner PRIVMSG #go :hello", ":friend PRIVMSG me :private"} {
		m, e := irc.Parse(raw)
		if e != nil {
			t.Fatal(e)
		}
		s.Apply(m)
	}
	if len(s.Roster.Members("#go")) != 3 {
		t.Fatal("roster incomplete")
	}
	if HighestPrefix("&@") != "&" || HighestPrefix("~@") != "~" {
		t.Fatal("multiple prefixes")
	}
	if got := s.Buffer("friend").Lines; len(got) != 1 || !strings.Contains(got[0], "private") {
		t.Fatal(got)
	}
	b := s.Buffer("#go")
	for i := 0; i < 1200; i++ {
		b.Append("line")
	}
	if len(b.Lines) != 1000 {
		t.Fatal("unbounded history")
	}
	p := Profile{SSHSecret: "ssh-canary", RelayTOTP: "totp-canary", RememberPassword: true}
	data, _ := json.Marshal(p)
	if strings.Contains(string(data), "canary") {
		t.Fatal("serialized secret")
	}
}

func TestHistoryMergeDoesNotReplayRosterOrUnread(t *testing.T) {
	s := NewState("me")
	live, _ := irc.Parse("@time=2026-11-10T10:01:00Z;msgid=new :alice PRIVMSG #go :me: hello")
	s.Apply(live)
	old, _ := irc.Parse("@time=2026-11-10T10:00:00Z;msgid=old :bob PRIVMSG #go :older")
	s.Message(old, true)
	s.Message(live, true)
	b := s.Buffer("#go")
	if len(b.Lines) != 2 || !strings.Contains(b.Lines[0], "older") || b.Unread != 1 || b.Highlights != 1 {
		t.Fatalf("bad merge: %+v", b)
	}
	b.MarkRead(live.Time(time.Now()))
	if b.Unread != 0 || b.Highlights != 0 {
		t.Fatal("read marker did not clear unread")
	}
	s.Message(old, true)
	if len(b.Lines) != 2 {
		t.Fatal("duplicate history")
	}
}

func TestMentionMatching(t *testing.T) {
	for text, want := range map[string]bool{
		"hey alex!": true, "alexander": false, "pre-alex": false, "ALEX: ping": true,
		"\x02alex\x02 look": true, "\x0304alex\x03,": true,
		"see #alex": false, "joined #alex.": false, "&alex is open": false, "#alex #other alex": true,
		"(alex)": true, "#chan alex: hi": true,
	} {
		if Mention(text, "alex") != want {
			t.Errorf("%q: want %v", text, want)
		}
	}
	if !Mention("hi, Åsa", "åsa") || Mention("anything", "") {
		t.Fatal("unicode or empty nick")
	}
}

func TestIsHighlight(t *testing.T) {
	r := irc.NewRoster()
	if IsHighlight(r, "me", "me", "me me me", nil) {
		t.Fatal("own message highlighted")
	}
	if !IsHighlight(r, "me", "bob", "hello me", nil) || IsHighlight(r, "me", "bob", "hello", nil) {
		t.Fatal("nick mention")
	}
	if !IsHighlight(r, "me", "bob", "deploy done", []string{" deploy "}) {
		t.Fatal("extra word")
	}
	if !IsHighlight(r, "[me]", "bob", "hi {me}", nil) {
		t.Fatal("rfc1459 case mapping")
	}
	if IsHighlight(r, "me", "bob", "something happened in #me", nil) || IsHighlight(r, "me", "bob", "go to #deploy", []string{"deploy"}) {
		t.Fatal("a channel name counted as a mention")
	}
	if !IsHighlight(r, "me", "bob", "watch #ops", []string{"#ops"}) {
		t.Fatal("a keyword that is itself a channel name stopped matching")
	}
}

func TestStateTracksTopic(t *testing.T) {
	s := NewState("alex")
	for raw, want := range map[string]string{
		":srv 332 alex #go :Welcome to Go":   "Welcome to Go",
		":mira!m@h TOPIC #go :New topic":     "New topic",
		":srv 331 alex #go :No topic is set": "",
	} {
		m, err := irc.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		s.Apply(m)
		if got := s.Buffer("#go").Topic; got != want {
			t.Fatalf("%s: topic %q, want %q", raw, got, want)
		}
	}
}

func TestServerNoticesGoToServerBuffer(t *testing.T) {
	s := NewState("me")
	for _, line := range []string{":irc.example NOTICE * :*** Looking up your hostname", ":irc.example NOTICE me :You are connected"} {
		m, err := irc.Parse(line)
		if err != nil {
			t.Fatal(err)
		}
		s.Apply(m)
	}
	if len(s.Buffers) != 1 || len(s.Buffer("Server").Entries) != 2 {
		names := []string{}
		for _, b := range s.Buffers {
			names = append(names, b.Name)
		}
		t.Fatalf("server notices opened buffers %v", names)
	}
	m, _ := irc.Parse(":NickServ!NickServ@services. NOTICE me :Identify please")
	s.Apply(m)
	if len(s.Buffer("NickServ").Entries) != 1 {
		t.Fatal("services notices keep their own query")
	}
}

// A message carries its padlock to the transcript entry as data.
func TestEntryTakesItsLockFromTheMessageTag(t *testing.T) {
	s := NewState("me")
	s.Apply(irc.Message{Prefix: "bob!b@h", Command: "PRIVMSG", Params: []string{"me", "secret"}, Tags: map[string]string{otr.LockTag: "verified"}})
	s.Apply(irc.Message{Prefix: "carol!c@h", Command: "PRIVMSG", Params: []string{"me", "plain chat"}})
	if got := s.Buffer("bob").Entries[0].Lock; got != otr.LockVerified {
		t.Fatalf("bob's lock %q", got)
	}
	if got := s.Buffer("carol").Entries[0].Lock; got != otr.LockNone {
		t.Fatalf("carol's lock %q", got)
	}
}
