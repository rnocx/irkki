package core

import (
	"testing"

	"github.com/rnocx/irkki/internal/irc"
)

func parse(t *testing.T, line string) irc.Message {
	t.Helper()
	m, err := irc.Parse(line)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestStandardReplyText(t *testing.T) {
	cases := []struct{ line, target, text string }{
		{":srv FAIL JOIN NEED_REGISTRATION #foo :You need an account", "#foo", "FAIL JOIN (NEED_REGISTRATION): You need an account"},
		{":srv FAIL CHATHISTORY INVALID_PARAMS :Bad timestamp", "Server", "FAIL CHATHISTORY (INVALID_PARAMS): Bad timestamp"},
		{":srv NOTE * ACCOUNT_REQUIRED :Please register", "Server", "NOTE (ACCOUNT_REQUIRED): Please register"},
		{":srv WARN BOUNCER BIND_FAILED net1 #chan :Could not bind", "#chan", "WARN BOUNCER (BIND_FAILED) net1: Could not bind"},
	}
	for _, c := range cases {
		target, text, ok := StandardReply(parse(t, c.line))
		if !ok || target != c.target || text != c.text {
			t.Errorf("%s\n got %q %q %v\nwant %q %q", c.line, target, text, ok, c.target, c.text)
		}
	}
	for _, line := range []string{":srv FAIL JOIN :too short", ":srv PRIVMSG #a :FAIL JOIN X :y", ":srv 001 me :hi"} {
		if _, _, ok := StandardReply(parse(t, line)); ok {
			t.Errorf("%q should not be a standard reply", line)
		}
	}
}

func TestStateFilesStandardRepliesWhereTheyBelong(t *testing.T) {
	s := NewState("me")
	s.Apply(parse(t, ":srv FAIL JOIN NEED_REGISTRATION #foo :You need an account"))
	s.Apply(parse(t, ":srv NOTE * HELLO :Welcome back"))
	foo := s.Buffer("#foo")
	if len(foo.Lines) != 1 || foo.Lines[0] != "FAIL JOIN (NEED_REGISTRATION): You need an account" || foo.Unread != 1 {
		t.Fatalf("#foo: %+v unread %d", foo.Lines, foo.Unread)
	}
	srv := s.Buffer("Server")
	if len(srv.Lines) != 1 || srv.Lines[0] != "NOTE (HELLO): Welcome back" || srv.Unread != 0 {
		t.Fatalf("Server: %+v unread %d", srv.Lines, srv.Unread)
	}
}
