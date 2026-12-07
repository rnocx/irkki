package core

import (
	"testing"
	"time"
)

func TestTypingTracker(t *testing.T) {
	now := time.Unix(1000, 0)
	tr := NewTyping(nil)
	tr.Set("#Go", "Alice", "active", now)
	tr.Set("#go", "bob", "paused", now)
	if got := tr.Who("#GO", now.Add(time.Second)); len(got) != 2 {
		t.Fatalf("both typing: %v", got)
	}
	if got := tr.Who("#go", now); got[0] != "Alice" {
		t.Fatalf("keeps case: %v", got)
	}
	if got := tr.Who("#go", now.Add(7*time.Second)); len(got) != 1 || got[0] != "bob" {
		t.Fatalf("active expires after 6s, paused after 30s: %v", got)
	}
	tr.Set("#go", "bob", "done", now)
	if tr.Any("#go", now) {
		t.Fatal("done clears")
	}
	tr.Set("#a", "x", "active", now)
	tr.Set("#b", "x", "active", now)
	tr.ClearNick("X")
	if tr.Any("#a", now) || tr.Any("#b", now) {
		t.Fatal("ClearNick")
	}
	tr.Set("#a", "x", "active", now)
	tr.ClearBuffer("#A")
	if tr.Any("#a", now) {
		t.Fatal("ClearBuffer")
	}
}

func TestTypingText(t *testing.T) {
	cases := map[string][]string{
		"":                       nil,
		"a is typing…":           {"a"},
		"a and b are typing…":    {"a", "b"},
		"a, b and c are typing…": {"a", "b", "c"},
		"4 people are typing…":   {"a", "b", "c", "d"},
	}
	for want, names := range cases {
		if got := TypingText(names); got != want {
			t.Errorf("%v: %q want %q", names, got, want)
		}
	}
}

func TestTypingSender(t *testing.T) {
	var s TypingSender
	now := time.Unix(0, 0)
	state := func(a []TypingAction) string {
		if len(a) == 0 {
			return ""
		}
		return a[0].Buffer + ":" + a[0].State
	}
	if got := state(s.Input("#a", "h", now)); got != "#a:active" {
		t.Fatal(got)
	}
	if got := s.Input("#a", "he", now.Add(time.Second)); len(got) != 0 {
		t.Fatalf("throttled: %v", got)
	}
	if got := state(s.Input("#a", "hel", now.Add(3*time.Second))); got != "#a:active" {
		t.Fatalf("resend after 3s: %q", got)
	}
	if got := s.Idle(now.Add(4 * time.Second)); len(got) != 0 {
		t.Fatalf("not idle yet: %v", got)
	}
	if got := state(s.Idle(now.Add(9 * time.Second))); got != "#a:paused" {
		t.Fatal(got)
	}
	if got := s.Idle(now.Add(20 * time.Second)); len(got) != 0 {
		t.Fatal("paused only once")
	}
	if got := state(s.Input("#a", "help", now.Add(21*time.Second))); got != "#a:active" {
		t.Fatalf("typing again after pause: %q", got)
	}
	if got := state(s.Input("#a", "", now.Add(22*time.Second))); got != "#a:done" {
		t.Fatalf("clearing: %q", got)
	}
	if got := s.Input("#a", "", now.Add(23*time.Second)); len(got) != 0 {
		t.Fatal("already done")
	}
}

func TestTypingSenderIgnoresCommandsAndSwitchesBuffers(t *testing.T) {
	var s TypingSender
	now := time.Unix(0, 0)
	if got := s.Input("#a", "/join #x", now); len(got) != 0 {
		t.Fatalf("slash commands send nothing: %v", got)
	}
	if got := s.Input("#a", "//literal", now); len(got) != 1 {
		t.Fatalf("// is a chat line: %v", got)
	}
	got := s.Input("#b", "hi", now.Add(time.Second))
	if len(got) != 2 || got[0] != (TypingAction{"#a", "done"}) || got[1] != (TypingAction{"#b", "active"}) {
		t.Fatalf("buffer switch: %v", got)
	}
	s.Sent()
	if got := s.Stop(); len(got) != 0 {
		t.Fatalf("Sent ends it without a done: %v", got)
	}
	s.Input("#b", "x", now.Add(2*time.Second))
	if got := s.Stop(); len(got) != 1 || got[0].State != "done" {
		t.Fatalf("Stop: %v", got)
	}
	if got := s.Input("", "x", now); len(got) != 0 {
		t.Fatalf("no buffer: %v", got)
	}
}
