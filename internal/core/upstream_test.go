package core

import (
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/irc"
)

func TestUpstreamLines(t *testing.T) {
	for line, want := range map[string]bool{
		":s 001 me :Welcome":                        true,
		":s 372 me :- banner":                       true,
		":irc.net NOTICE * :Looking up":             true,
		":me NOTICE NickServ :identify hunter2":     false,
		":oldme NOTICE NickServ :identify hunter2":  false,
		"ERROR :Closing Link":                       true,
		":s 324 me #go +nt":                         true,
		":s 324 me #go +ntk hunter2":                false,
		":s 696 me #go k hunter2 :bad":              false,
		":NickServ NOTICE me :register":             true,
		":ann!u@h PRIVMSG me :\x01VERSION\x01":      true,
		":s TAGMSG me":                              false,
		":s FAIL REGISTER BAD_ACCOUNT :No such one": true,
	} {
		m, err := irc.Parse(line)
		if err != nil {
			t.Fatal(line, err)
		}
		s := NewState("me")
		s.Apply(m)
		entries := s.Buffer("Server").Entries
		if len(entries) != 1 {
			t.Fatal(line, "lines in Server:", len(entries))
		}
		if entries[0].Upstream != want {
			t.Error(line, "upstream", !want)
		}
	}
}

func TestRelayUpstream(t *testing.T) {
	const hidden, server, person = 0, 1, 2
	for _, tc := range []struct {
		tags    []string
		message string
		want    int
	}{
		{nil, "irc: connected", hidden},
		{[]string{"exec_stdout"}, "script output", hidden},
		{[]string{"irc_001", "irc_numeric", "nick_irc.libera.chat"}, "Welcome", server},
		{[]string{"irc_notice", "nick_irc.libera.chat"}, "*** Looking up", server},
		{[]string{"irc_error"}, "Closing Link", server},
		{[]string{"irc_snotice"}, "server notice", server},
		{[]string{"irc_notice", "nick_NickServ"}, "register", server},
		{[]string{"irc_notice", "irc_tag_time=2026-01-01T00:00:00Z", "nick_ann"}, "ann: hi", person},
		{[]string{"irc_notice", "nick_ann"}, "-ann-\thi", person},
		{[]string{"irc_notice", "nick_oldme"}, "-oldme:NickServ-\tidentify hunter2", hidden},
		{[]string{"irc_notice", "nick_oldme"}, "Notiz -> NickServ: identify hunter2", hidden},
		{[]string{"irc_privmsg", "irc_ctcp", "nick_ann"}, "CTCP VERSION", person},
		{[]string{"irc_ctcp"}, "ann VERSION", person},
		{[]string{"nick_ann"}, "hello", hidden},
		{[]string{"nick_irc.libera.chat"}, "*** Looking up", server},
		{[]string{"nick_NickServ"}, "register", server},
		{[]string{"irc_notice", "notify_private", "nick_me"}, "Notice -> NickServ: identify hunter2", hidden},
		{[]string{"irc_batch_type_netsplit", "nick_ann"}, "hello", hidden},
		{[]string{"irc_quit", "nick_ann"}, "ann has quit", hidden},
		{[]string{"irc_notify", "irc_notify_join", "nick_ann"}, "ann has connected", hidden},
		{[]string{"irkki_notice"}, "could not load history", hidden},
		{[]string{"irc_privmsg", "self_msg", "nick_me"}, "MSG(nickserv): identify", hidden},
		{[]string{"irc_324", "nick_irc.libera.chat"}, "Channel #go: +nk hunter2", hidden},
		{[]string{"irc_324", "nick_irc.libera.chat"}, "Channel #go: +nt", server},
		{[]string{"irc_696"}, "bad key", hidden},
	} {
		prefix, message := "--", tc.message
		if p, m, ok := strings.Cut(message, "\t"); ok {
			prefix, message = p, m
		}
		upstream, personal := RelayUpstream(tc.tags, prefix, message)
		got := hidden
		if upstream {
			got = server
			if personal {
				got = person
			}
		}
		if got != tc.want {
			t.Error(tc.tags, tc.message, got)
		}
	}
}

func TestIncomingNoticePrefixes(t *testing.T) {
	for _, test := range []struct {
		prefix, message string
		want            bool
	}{
		{"--", "ann: hi", true},
		{"=!=", "ann: hi", true},
		{"=!=", "Notice -> NickServ: identify pw", false},
		{"-ann-", "hi", true},
		{"--", "Notice(me) -> NickServ: identify pw", false},
	} {
		if got := incomingNotice("ann", test.prefix, test.message); got != test.want {
			t.Errorf("%q %q: %v", test.prefix, test.message, got)
		}
	}
}
