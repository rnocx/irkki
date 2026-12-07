package completion

import "testing"

func TestMidLineUnicodeCyclingAndEmoji(t *testing.T) {
	s := Begin("héllo al remaining", 8, []string{"alice", "alex"}, nil, Commands)
	if s == nil {
		t.Fatal("no matches")
	}
	value, cursor := s.Apply()
	if value != "héllo alex remaining" || cursor != 10 {
		t.Fatal(value, cursor)
	}
	if !s.Cycle(value, cursor, false) {
		t.Fatal("cannot cycle")
	}
	value, cursor = s.Apply()
	if value != "héllo alice remaining" {
		t.Fatal(value)
	}
	if !s.Cycle(value, cursor, true) {
		t.Fatal("cannot cycle backwards")
	}
	value, _ = s.Apply()
	if value != "héllo alex remaining" {
		t.Fatal(value)
	}
	if s.Cycle("new draft", 3, false) {
		t.Fatal("cycled stale text")
	}
	s = Begin("alic trailing", 2, []string{"alice"}, nil, Commands)
	value, _ = s.Apply()
	if value != "alice: trailing" {
		t.Fatal("token suffix duplicated", value)
	}
	s = Begin(":peng", 5, nil, nil, Commands)
	value, _ = s.Apply()
	if value != "🐧 " {
		t.Fatal(value)
	}
}
func TestRemoteOffsetsAndUntrustedCandidates(t *testing.T) {
	s := Remote("/set wee after", 8, 5, []string{"weechat.color", "\x1b]52;c;bad\a", "bad\ncommand"}, true)
	value, _ := s.Apply()
	if value != "/set weechat.color after" || len(s.Matches) != 1 {
		t.Fatal(value, s.Matches)
	}
	if Remote("text", 2, 3, []string{"x"}, true) != nil {
		t.Fatal("accepted invalid position")
	}
}
