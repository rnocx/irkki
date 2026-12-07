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
