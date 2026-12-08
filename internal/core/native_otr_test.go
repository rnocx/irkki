package core

import "testing"

func TestWeeChatOwnsOTR(t *testing.T) {
	for _, tc := range []struct {
		backend, name string
		want          bool
	}{
		{"weechat", "/otr", true},
		{"weechat", "/OTR", true},
		{"weechat", "/join", false},
		{"", "/otr", false},
		{"soju", "/otr", false},
		{"injected-api", "/otr", false},
	} {
		if got := WeeChatOwnsCommand(tc.backend, tc.name); got != tc.want {
			t.Errorf("%q %q: got %v", tc.backend, tc.name, got)
		}
	}
}

func TestWeeChatHelpGoesToWeeChat(t *testing.T) {
	for _, tc := range []struct {
		backend, text string
		forward       bool
		local         string
	}{
		{"weechat", "/help", true, "/help"},
		{"weechat", "/help otr", true, "/help otr"},
		{"weechat", "/HELP irc.look.color_nicks_in_names", true, "/HELP irc.look.color_nicks_in_names"},
		{"weechat", "/help irkki", false, "/help"},
		{"weechat", "/help irkki script", false, "/help script"},
		{"weechat", "/help  Irkki   join", false, "/help join"},
		{"weechat", "/helpful", false, "/helpful"},
		{"weechat", "hello", false, "hello"},
		{"", "/help", false, "/help"},
		{"soju", "/help otr", false, "/help otr"},
		{"injected-api", "/help", false, "/help"},
	} {
		forward, local := WeeChatHelp(tc.backend, tc.text)
		if forward != tc.forward || local != tc.local {
			t.Errorf("%q %q: got %v %q, want %v %q", tc.backend, tc.text, forward, local, tc.forward, tc.local)
		}
	}
}
