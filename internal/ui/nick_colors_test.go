package ui

import (
	"github.com/rnocx/irkki/internal/irc"
	"image/color"
	"testing"
)

func sameColor(a, b color.Color) bool {
	ar, ag, ab, aa := a.RGBA()
	br, bg, bb, ba := b.RGBA()
	return ar == br && ag == bg && ab == bb && aa == ba
}

func TestNicklistColorsKeepHeadingsAndModes(t *testing.T) {
	_, v, _ := unifiedFixture(t)
	tag := v.nickTag("", "")
	for _, rank := range []struct {
		prefix, heading string
		slot            int
	}{{"~", "Owners", 1}, {"&", "Admins", 4}, {"@", "Operators", 2}, {"%", "Half-Op", 6}, {"+", "Voiced", 3}} {
		v.nickRows = []nickRow{{Header: rank.heading, Slot: rank.slot}, {Member: irc.Member{Nick: "mira", Prefix: rank.prefix + map[string]string{"~": "@+", "&": "@+", "@": "+", "%": "+"}[rank.prefix]}}}
		for _, enabled := range []bool{false, true} {
			v.colorNicklist = enabled
			v.updateNickRow(0, tag)
			headingColor := tag.text.Color
			if !sameColor(headingColor, nickRankColor(rank.slot)) {
				t.Fatal("heading lost rank color")
			}
			v.updateNickRow(1, tag)
			if tag.prefix != rank.prefix || !sameColor(tag.prefixText.Color, headingColor) {
				t.Fatal("mode did not match heading")
			}
			expected := foreground
			if enabled {
				expected = nickColor("mira")
			}
			if !sameColor(tag.text.Color, expected) {
				t.Fatal("nickname color setting ignored")
			}
		}
	}
	v.nickRows = []nickRow{{Member: irc.Member{Nick: "plain"}}}
	v.updateNickRow(0, tag)
	if tag.prefix != " " || tag.label != "  plain" {
		t.Fatal("recycled row retained mode")
	}
	// Chat nick tags remain colored even when nicklist coloring is disabled.
	v.colorNicklist = false
	chatNick := v.nickTag("mira", "mira")
	if !sameColor(chatNick.text.Color, nickColor("mira")) {
		t.Fatal("chat nickname coloring changed")
	}
}

func TestHighestNickPrefix(t *testing.T) {
	for input, want := range map[string]string{"&@": "&", "~@": "~", "+@%": "@", "%+": "%", "+": "+", "": ""} {
		if got := highestNickPrefix(input); got != want {
			t.Errorf("%q: got %q, want %q", input, got, want)
		}
	}
}
