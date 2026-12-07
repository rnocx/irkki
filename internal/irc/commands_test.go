package irc

import (
	"bufio"
	"net"
	"testing"
	"time"
)

func TestCommandWireAndValidation(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	b.SetDeadline(time.Now().Add(3 * time.Second))
	c := &Client{conn: a}
	reader := bufio.NewReader(b)
	for _, tc := range []struct {
		call func() error
		want string
	}{{func() error { return c.Part("#go", "taking a break") }, "PART #go :taking a break\r\n"}, {func() error { return c.Nick("newnick") }, "NICK newnick\r\n"}, {func() error { return c.Whois("mira") }, "WHOIS mira\r\n"}, {func() error { return c.Topic("#go") }, "TOPIC #go\r\n"}, {func() error { return c.SetTopic("#go", "A new topic") }, "TOPIC #go :A new topic\r\n"}, {func() error { return c.SetTopic("#go", "") }, "TOPIC #go :\r\n"}, {func() error { return c.Action("#go", "waves") }, "PRIVMSG #go :\x01ACTION waves\x01\r\n"}} {
		done := make(chan error, 1)
		go func() { done <- tc.call() }()
		line, err := reader.ReadString('\n')
		if err != nil || line != tc.want {
			t.Fatalf("got %q, want %q: %v", line, tc.want, err)
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	invalid := []func() error{func() error { return c.Part("", "") }, func() error { return c.Part("#go", "bye\r\nQUIT") }, func() error { return c.Nick("bad name") }, func() error { return c.Whois("a,b") }, func() error { return c.Topic("nick") }, func() error { return c.SetTopic("#go", "bad\nQUIT") }, func() error { return c.Action("#go", "bad\x01reply") }}
	for _, call := range invalid {
		if err := call(); err == nil {
			t.Fatal("invalid command accepted")
		}
	}
}
