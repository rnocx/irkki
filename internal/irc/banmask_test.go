package irc

import "testing"

func TestBanMaskStyles(t *testing.T) {
	info := UserInfo{User: "~joe", Host: "host.domain.se"}
	want := map[string]string{
		"host":      "*!*@host.domain.se",
		"ident":     "*!*~joe@*",
		"nickhost":  "bob!*@host.domain.se",
		"identhost": "*!~joe@host.domain.se",
		"domain":    "*!*@*.domain.se",
	}
	for style, mask := range want {
		if got, err := BanMask(style, "bob", info); err != nil || got != mask {
			t.Errorf("%s = %q, %v; want %q", style, got, err, mask)
		}
	}
	if len(BanMasks) != len(want) {
		t.Errorf("menu offers %d styles, expected %d", len(BanMasks), len(want))
	}
}

func TestBanMaskDomainLeavesHostsItCannotWiden(t *testing.T) {
	for host, want := range map[string]string{
		"192.0.2.7":              "*!*@192.0.2.7",
		"2001:db8::1":            "*!*@2001:db8::1",
		"libera/staff/bob":       "*!*@libera/staff/bob",
		"domain.se":              "*!*@domain.se",
		"a.b.domain.se":          "*!*@*.b.domain.se",
		"user/example.org/cloak": "*!*@user/example.org/cloak",
	} {
		if got, _ := BanMask("domain", "bob", UserInfo{User: "u", Host: host}); got != want {
			t.Errorf("%s: got %q want %q", host, got, want)
		}
	}
}

func TestBanMaskNeedsAKnownHostmask(t *testing.T) {
	if _, err := BanMask("host", "bob", UserInfo{}); err == nil {
		t.Error("an unknown user must not produce a mask")
	}
}
