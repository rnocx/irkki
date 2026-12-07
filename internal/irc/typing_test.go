package irc

import (
	"bufio"
	"net"
	"testing"
)

func TestTypingOf(t *testing.T) {
	m, err := Parse("@+typing=active :alice!a@host TAGMSG #go")
	if err != nil {
		t.Fatal(err)
	}
	target, nick, state, ok := TypingOf(m)
	if !ok || target != "#go" || nick != "alice" || state != "active" {
		t.Fatal(target, nick, state, ok)
	}
	old, _ := Parse("@+draft/typing=paused :bob!b@host TAGMSG me")
	if _, nick, state, ok := TypingOf(old); !ok || nick != "bob" || state != "paused" {
		t.Fatal("draft name", nick, state, ok)
	}
	for _, line := range []string{"@+typing=bogus :a!a@h TAGMSG #go", ":a!a@h TAGMSG #go", "@+typing=active :a!a@h PRIVMSG #go :hi"} {
		m, _ := Parse(line)
		if _, _, _, ok := TypingOf(m); ok {
			t.Errorf("%q should not be a typing notification", line)
		}
	}
}

func TestTypingWritesTagmsgOnlyWithMessageTags(t *testing.T) {
	c := &Client{}
	if err := c.Typing("#go", "active"); err != nil {
		t.Fatal(err)
	}
	if err := c.Typing("#go", "bogus"); err == nil {
		t.Fatal("bad state accepted")
	}
	if err := c.Typing("bad target", "active"); err == nil {
		t.Fatal("bad target accepted")
	}
}

func TestTypingWireFormat(t *testing.T) {
	server, client := net.Pipe()
	defer server.Close()
	defer client.Close()
	c := &Client{conn: client, caps: newCapState()}
	c.caps.enabled["message-tags"] = true
	got := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(server).ReadString('\n')
		got <- line
	}()
	if err := c.Typing("#go", TypingActive); err != nil {
		t.Fatal(err)
	}
	if line := <-got; line != "@+typing=active TAGMSG #go\r\n" {
		t.Fatalf("wire: %q", line)
	}
	if err := c.Typing("Server", TypingActive); err != nil {
		t.Fatal(err)
	}
}
