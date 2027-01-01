package irc

import (
	"bufio"
	"net"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestChatPartsPreserveUTF8AndIncludePrefixAndActionBudget(t *testing.T) {
	for _, action := range []bool{false, true} {
		c := &Client{nick: "my-long-nickname", config: Config{User: "username"}}
		text := strings.Repeat("å🙂 abc ", 150)
		parts, err := c.ChatParts("#long-channel", text, action)
		if err != nil || len(parts) < 2 || strings.Join(parts, "") != text {
			t.Fatalf("split: %v", err)
		}
		for _, part := range parts {
			prefix := ":" + c.nick + "!" + strings.Repeat("u", 32) + "@" + strings.Repeat("h", 253) + " "
			if action {
				part = "\x01ACTION " + part + "\x01"
			}
			if !utf8.ValidString(part) || len(prefix+"PRIVMSG #long-channel :"+part) > 510 {
				t.Fatal("invalid wire part")
			}
		}
	}
}

func TestSendChatSplitsActionsAndRejectsUnsafeTextBeforeWriting(t *testing.T) {
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()
	c := &Client{conn: left, nick: "me"}
	text := strings.Repeat("🙂", 150)
	parts, err := c.ChatParts("#go", text, true)
	if err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() { _, err := c.SendChat("#go", text, true); result <- err }()
	r := bufio.NewReader(right)
	for _, part := range parts {
		line, err := r.ReadString('\n')
		if err != nil || line != "PRIVMSG #go :\x01ACTION "+part+"\x01\r\n" {
			t.Fatalf("wire = %q, %v", line, err)
		}
	}
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"bad\nQUIT", "bad\x00", strings.Repeat("a", 20000)} {
		if _, err := c.SendChat("#go", text, false); err == nil {
			t.Fatal("unsafe or excessive chat accepted")
		}
	}
}

// With our hostmask known, a line is only cut when the server would cut it.
func TestChatPartsUseTheKnownHostmask(t *testing.T) {
	c := &Client{nick: "me", config: Config{User: "me"}}
	text := strings.Repeat("word ", 70)
	if parts, err := c.ChatParts("#go", text, false); err != nil || len(parts) < 3 {
		t.Fatal("before the hostmask is known", len(parts), err)
	}
	c.learnPrefix(Message{Prefix: "me!~me@host.example.net", Command: "JOIN", Params: []string{"#go"}})
	if parts, err := c.ChatParts("#go", text, false); err != nil || len(parts) != 1 {
		t.Fatal("after our own join", len(parts), err)
	}
	long := "me!~me@" + strings.Repeat("h", 253)
	c.learnPrefix(Message{Prefix: long, Command: "JOIN", Params: []string{"#go"}})
	for _, action := range []bool{false, true} {
		for _, text := range []string{strings.Repeat("åäö 🙂 ", 90), strings.Repeat("x", 900)} {
			parts, err := c.ChatParts("#go", text, action)
			if err != nil || len(parts) < 2 || strings.Join(parts, "") != text {
				t.Fatal("split", len(parts), err)
			}
			for i, part := range parts {
				if i < len(parts)-1 && strings.Contains(text, " ") && !strings.HasSuffix(part, " ") {
					t.Fatalf("cut inside a word: %q", part)
				}
				if action {
					part = "\x01ACTION " + part + "\x01"
				}
				if !utf8.ValidString(part) || len(":"+long+" PRIVMSG #go :"+part) > 510 {
					t.Fatal("too long for the wire", len(part))
				}
			}
		}
	}
}
