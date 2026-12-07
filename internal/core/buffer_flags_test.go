package core

import (
	"testing"

	"github.com/rnocx/irkki/internal/irc"
)

func TestBufferFlagsSurviveSettingsRoundTrip(t *testing.T) {
	r := irc.NewRoster()
	var p Profile
	p.SetBufferFlag(r, "#Go", FlagMute, true)
	p.SetBufferFlag(r, "#go", FlagHideEvents, true)
	if !p.BufferFlag(r, "#GO", FlagMute) || !p.BufferFlag(r, "#go", FlagHideEvents) {
		t.Fatal("flags not set")
	}
	var q Profile
	q.SetBufferSettings("", p.BufferSettingsFor(""))
	if !q.BufferFlag(r, "#go", FlagMute) || !q.BufferFlag(r, "#go", FlagHideEvents) {
		t.Fatal("top-level settings dropped the flags")
	}
	child := ChildProfile(Profile{NetworkSettings: map[string]BufferSettings{"7": p.BufferSettingsFor("")}}, "c", "7", "net")
	if !child.BufferFlag(r, "#go", FlagMute) {
		t.Fatal("child profile dropped the flags")
	}
	p.SetBufferFlag(r, "#go", FlagMute, false)
	if p.BufferFlag(r, "#go", FlagMute) || !q.BufferFlag(r, "#go", FlagMute) {
		t.Fatal("a copy shared the map")
	}
	if p.BufferFlag(r, "#go", "bogus") {
		t.Fatal("unknown flag reported on")
	}
}
