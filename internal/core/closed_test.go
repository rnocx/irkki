package core

import (
	"testing"

	"github.com/rnocx/irkki/internal/irc"
)

func TestClosedBuffersFoldNames(t *testing.T) {
	r := irc.NewRoster()
	var c ClosedBuffers
	c = c.Close(r, "#Go")
	if !c.Has(r, "#go") || c.Has(r, "#other") {
		t.Fatal("fold")
	}
	if !c.Reopen(r, "#GO") || c.Has(r, "#go") || c.Reopen(r, "#go") {
		t.Fatal("reopen")
	}
}

func TestSwallowsOnlyMessagesForClosedConversations(t *testing.T) {
	r := irc.NewRoster()
	var c ClosedBuffers
	c = c.Close(r, "#old").Close(r, "me").Close(r, "*")
	parse := func(line string) irc.Message {
		m, err := irc.Parse(line)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	for line, want := range map[string]bool{
		":srv 372 me :- MOTD":             false, // numerics address our nick
		":srv 001 me :Welcome":            false,
		":srv NOTICE * :*** Looking up":   false, // pre-registration notice
		":alice!a@h PRIVMSG me :hi":       false, // private messages reopen their own buffer
		":alice!a@h PRIVMSG #old :hello":  true,
		":alice!a@h PRIVMSG #open :hello": false,
		":alice!a@h JOIN #old":            true,
		":srv 332 me #old :topic":         false, // still addressed to us
		"PING :x":                         false,
	} {
		if got := c.Swallows(r, "me", parse(line)); got != want {
			t.Errorf("%q: swallowed=%v, want %v", line, got, want)
		}
	}
}
