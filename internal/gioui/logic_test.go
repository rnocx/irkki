package gioui

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
)

func fold(s string) string { return strings.ToLower(s) }

func TestOrderBuffersGroupsAndSorts(t *testing.T) {
	got := orderBuffers([]string{"zed", "#Beta", "Server", "#alpha", "Amy"}, nil, fold)
	want := []string{"Server", "#alpha", "#Beta", "Amy", "zed"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestOrderBuffersSavedOrderKeepsServerFirst(t *testing.T) {
	got := orderBuffers([]string{"Server", "#a", "#b", "#c"}, []string{"#c", "Server", "#a"}, fold)
	want := []string{"Server", "#c", "#a", "#b"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestSplitEntry(t *testing.T) {
	at := time.Date(2026, 1, 2, 10, 42, 7, 0, time.Local)
	cases := []struct {
		name string
		e    core.Entry
		want line
	}{
		{"chat", core.Entry{Text: "<Mira> hi: there > you", At: at}, line{Time: "10:42:07", Nick: "Mira", NickColor: "Mira", Body: "hi: there > you", Kind: lineChat}},
		{"action", core.Entry{Text: "* Mira waves", At: at}, line{Time: "10:42:07", Nick: "*", NickColor: "Mira", Body: "Mira waves", Kind: lineAction}},
		{"join", core.Entry{Text: "* Mira joined #x", At: at, Kind: core.EventJoin}, line{Time: "10:42:07", Nick: "->", Body: "Mira joined #x", Kind: lineEvent, Event: core.EventJoin}},
		{"notice", core.Entry{Text: "*** Welcome", At: at}, line{Time: "10:42:07", Body: "*** Welcome", Kind: lineNotice}},
		{"angle without nick", core.Entry{Text: "<> broken", At: at}, line{Time: "10:42:07", Body: "<> broken", Kind: lineNotice}},
		{"highlight", core.Entry{Text: "<a> b", At: at, Highlight: true}, line{Time: "10:42:07", Nick: "a", NickColor: "a", Body: "b", Kind: lineChat, Highlight: true}},
	}
	for _, c := range cases {
		if got := splitEntry(c.e); got != c.want {
			t.Errorf("%s: got %+v want %+v", c.name, got, c.want)
		}
	}
}

func TestNickColumnWidth(t *testing.T) {
	small := []core.Entry{{Text: "<al> x"}}
	if nickColumn(small) != 8 {
		t.Errorf("minimum width, got %d", nickColumn(small))
	}
	long := []core.Entry{{Text: "<averyveryverylongnicknamehere> x"}}
	if nickColumn(long) != 20 {
		t.Errorf("cap, got %d", nickColumn(long))
	}
	mid := []core.Entry{{Text: "<Christopher> x"}}
	if nickColumn(mid) != 12 {
		t.Errorf("fits nick plus gap, got %d", nickColumn(mid))
	}
}

func TestGroupedNickRows(t *testing.T) {
	members := []irc.Member{{Nick: "a", Prefix: "~"}, {Nick: "b", Prefix: "@"}, {Nick: "c", Prefix: "@+"}, {Nick: "d", Prefix: "+"}, {Nick: "e"}, {Nick: "f"}}
	rows := groupedNickRows(members, true)
	var shape []string
	for _, r := range rows {
		if r.Header != "" {
			shape = append(shape, r.Header)
		} else {
			shape = append(shape, r.Member.Nick)
		}
	}
	want := []string{"Owners", "a", "Operators", "b", "c", "Voiced", "d", "Users", "e", "f"}
	if !reflect.DeepEqual(shape, want) {
		t.Fatalf("got %v want %v", shape, want)
	}
	if rows[2].Count != 2 {
		t.Errorf("operator count %d", rows[2].Count)
	}
	if len(groupedNickRows(nil, true)) != 0 {
		t.Error("no members, no rows")
	}
}

func TestUngroupedNickRows(t *testing.T) {
	members := []irc.Member{{Nick: "a", Prefix: "~"}, {Nick: "e"}, {Nick: "b", Prefix: "@"}}
	rows := groupedNickRows(members, false)
	if len(rows) != 3 {
		t.Fatalf("rows %v", rows)
	}
	for i, r := range rows {
		if r.Header != "" || r.Member.Nick != members[i].Nick {
			t.Errorf("row %d = %+v, want %s in roster order", i, r, members[i].Nick)
		}
	}
}

func candidatesFrom(items ...string) func(string, bool) []string {
	return func(word string, _ bool) []string { return matchPrefix(word, items) }
}

func TestCompleteNickAtStartAddsColon(t *testing.T) {
	var c completer
	out, pos, ok := c.complete("em", 2, false, candidatesFrom("Emma", "Emil", "Kai"))
	if !ok || out != "Emma: " || pos != 6 {
		t.Fatalf("got %q %d %v", out, pos, ok)
	}
	out, pos, _ = c.complete(out, pos, false, candidatesFrom("Emma", "Emil", "Kai"))
	if out != "Emil: " || pos != 6 {
		t.Fatalf("cycle forward: %q %d", out, pos)
	}
	out, _, _ = c.complete(out, pos, true, candidatesFrom("Emma", "Emil", "Kai"))
	if out != "Emma: " {
		t.Fatalf("cycle back: %q", out)
	}
}

func TestCompleteMidSentenceKeepsTail(t *testing.T) {
	var c completer
	out, pos, ok := c.complete("hello ka how are you", 8, false, candidatesFrom("Kai"))
	if !ok || out != "hello Kai how are you" || pos != 10 {
		t.Fatalf("got %q %d %v", out, pos, ok)
	}
}

func TestCompleteCommandAndNoMatch(t *testing.T) {
	var c completer
	out, _, ok := c.complete("/jo", 3, false, candidatesFrom("/join", "/part"))
	if !ok || out != "/join " {
		t.Fatalf("got %q", out)
	}
	if out, _, ok = c.complete("zzz", 3, false, candidatesFrom("Kai")); ok || out != "zzz" {
		t.Fatalf("no match must leave text alone: %q %v", out, ok)
	}
	if _, _, ok = c.complete("", 0, false, candidatesFrom("Kai")); ok {
		t.Fatal("empty word must not complete")
	}
}

func TestCompleteRestartsAfterEdit(t *testing.T) {
	var c completer
	out, pos, _ := c.complete("e", 1, false, candidatesFrom("Emma", "Emil"))
	out += "x" // user typed something else
	if _, _, ok := c.complete(out, pos+1, false, candidatesFrom("Emma", "Emil")); ok {
		t.Fatal("edited text is a new word and has no match")
	}
}

func TestStripFormatting(t *testing.T) {
	in := "\x02bold\x02 \x0304,12red on blue\x03 plain\x0f"
	if got := stripFormatting(in); got != "bold red on blue plain" {
		t.Fatalf("got %q", got)
	}
}

func TestRankSlot(t *testing.T) {
	for prefix, want := range map[string]int{"~": 1, "&": 4, "@": 2, "%": 6, "+": 3, "": -1, "@+": 2} {
		if got := rankSlot(prefix); got != want {
			t.Errorf("rankSlot(%q)=%d want %d", prefix, got, want)
		}
	}
}
