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
