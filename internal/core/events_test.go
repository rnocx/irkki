package core

import (
	"testing"

	"github.com/rnocx/irkki/internal/irc"
)

func TestMembershipEventsAreClassified(t *testing.T) {
	s := NewState("me")
	s.Apply(irc.Message{Prefix: "me!u@h", Command: "JOIN", Params: []string{"#c"}})
	s.Apply(irc.Message{Prefix: "bob!u@h", Command: "JOIN", Params: []string{"#c"}})
	s.Apply(irc.Message{Prefix: "op!u@h", Command: "MODE", Params: []string{"#c", "+o", "bob"}})
	s.Apply(irc.Message{Prefix: "bob!u@h", Command: "PART", Params: []string{"#c"}})
	s.Apply(irc.Message{Prefix: "bob!u@h", Command: "JOIN", Params: []string{"#c"}})
	s.Apply(irc.Message{Prefix: "bob!u@h", Command: "QUIT", Params: []string{"bye"}})
	var kinds []EventKind
	for _, e := range s.Buffer("#c").Entries {
		kinds = append(kinds, e.Kind)
	}
	want := []EventKind{EventJoin, EventJoin, EventMode, EventPart, EventJoin, EventQuit}
	if len(kinds) != len(want) {
		t.Fatal(kinds)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Fatal(i, kinds)
		}
	}
	if EventJoin.Slot() != 2 || EventPart.Slot() != 1 || EventQuit.Slot() != 8 || EventMode.Slot() != 12 || EventMode.Hideable() {
		t.Fatal("colour slots or hideable set wrong")
	}
	if KindFromTags([]string{"x", "irc_quit"}) != EventQuit {
		t.Fatal("relay tags not classified")
	}
}

func TestEventMarkers(t *testing.T) {
	for kind, want := range map[EventKind]string{EventJoin: "-> bob joined", EventPart: "<- bob left", EventQuit: "<<- bob quit", EventMode: "-!- bob sets mode +o"} {
		text := map[EventKind]string{EventJoin: "* bob joined", EventPart: "-- bob left", EventQuit: "bob quit", EventMode: "<-- bob sets mode +o"}[kind]
		if got := kind.EventLine(text); got != want {
			t.Fatal(got, "!=", want)
		}
	}
}
