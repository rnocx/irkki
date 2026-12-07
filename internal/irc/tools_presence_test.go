package irc

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

func TestModerationAndCTCPWireValidation(t *testing.T) {
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()
	right.SetDeadline(time.Now().Add(3 * time.Second))
	c := &Client{conn: left}
	reader := bufio.NewReader(right)
	for _, test := range []struct{ input, want string }{
		{"/op bob", "MODE #go +o bob"}, {"/deop bob", "MODE #go -o bob"}, {"/voice bob", "MODE #go +v bob"}, {"/devoice bob", "MODE #go -v bob"}, {"/ban *!*@host", "MODE #go +b *!*@host"}, {"/unban *!*@host", "MODE #go -b *!*@host"}, {"/kick bob spam", "KICK #go bob :spam"}, {"/ctcp bob VERSION", "PRIVMSG bob :\x01VERSION\x01"}, {"/ctcp bob TIME", "PRIVMSG bob :\x01TIME\x01"},
	} {
		action, handled, err := ParseTool("#go", test.input)
		if !handled || err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- c.Tool(action) }()
		got, err := reader.ReadString('\n')
		if err != nil || got != test.want+"\r\n" {
			t.Fatal(got, err)
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if strings.ContainsAny(action.RelayCommand(), "\r\n\x00\x01") {
			t.Fatal("unsafe relay serialization")
		}
	}
	for _, input := range []string{"/op a,b", "/kick bob bye\nQUIT", "/ctcp bob DCC", "/ctcp bob PING\x01VERSION", "/op bob extra"} {
		if _, _, err := ParseTool("#go", input); err == nil {
			t.Fatal("accepted", input)
		}
	}
	for _, action := range []ToolAction{{Kind: "ctcp", Target: "bob", Text: "VERSION \x01DCC"}, {Kind: "ctcp", Target: "bob", Text: "VERSION extra"}, {Kind: "kick", Channel: "#go", Target: "bob", Text: "bye\nQUIT"}} {
		if err := c.Tool(action); err == nil {
			t.Fatal("unsafe action accepted")
		}
	}
	if _, _, err := ParseTool("bob", "/op alice"); err == nil {
		t.Fatal("moderation outside channel")
	}
}
func TestMonitorLifecycleLimitsAndPrivateIdentity(t *testing.T) {
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()
	right.SetDeadline(time.Now().Add(3 * time.Second))
	c := &Client{conn: left}
	if err := c.Monitor("bob", true); err != nil {
		t.Fatal(err)
	} // Pending until 005/001.
	c.supportMessage(Message{Params: []string{"me", "MONITOR=1", "WHOX"}})
	c.monitorReady = true
	reader := bufio.NewReader(right)
	done := make(chan error, 1)
	go func() { done <- c.flushMonitor() }()
	line, err := reader.ReadString('\n')
	if err != nil || line != "MONITOR + bob\r\n" {
		t.Fatal(line, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := c.Monitor("BOB", true); err != nil {
		t.Fatal("duplicate subscribe", err)
	}
	if err := c.Monitor("alice", true); err == nil {
		t.Fatal("server limit ignored")
	}
	go func() { done <- c.Monitor("bob", false) }()
	line, err = reader.ReadString('\n')
	if err != nil || line != "MONITOR - bob\r\n" {
		t.Fatal(line, err)
	}
	line, err = reader.ReadString('\n')
	if err != nil || line != "MONITOR + alice\r\n" {
		t.Fatal("pending monitor not restored", line, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	r := NewRoster()
	for _, line := range []string{":s 730 me :bob!user@host", ":s 311 me bob user host * :Bob Example", ":s 330 me bob account :logged in", ":s 301 me bob :Away", ":s 317 me bob 25 1700000000 :idle", ":s 671 me bob :secure"} {
		m, _ := Parse(line)
		r.Apply(m, "me")
	}
	info, ok := r.Info("BOB")
	if !ok || !info.Online || !info.Away || info.Account != "account" || !info.Secure || info.IdleSeconds != 25 {
		t.Fatal(info)
	}
	m, _ := Parse(":s 731 me :bob")
	r.Apply(m, "me")
	info, _ = r.Info("bob")
	if info.Online || !info.OnlineKnown {
		t.Fatal(info)
	}
	m, _ = Parse(":s 354 me 152 #go user host alice G account")
	r.Apply(m, "me")
	info, _ = r.Info("alice")
	if !info.Away || info.Account != "account" || info.Host != "host" {
		t.Fatal("WHOX fields", info)
	}
}

func TestMonitorAndWHOXNegotiationOnLiveConnection(t *testing.T) {
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()
	right.SetDeadline(time.Now().Add(3 * time.Second))
	c := &Client{conn: left, nick: "me", caps: newCapState()}
	if err := c.Monitor("bob", true); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events := make(chan Event, 16)
	go c.Run(ctx, events)
	write := func(line string) {
		t.Helper()
		if _, err := fmt.Fprint(right, line+"\r\n"); err != nil {
			t.Fatal(err)
		}
	}
	reader := bufio.NewReader(right)
	read := func(want string) {
		t.Helper()
		line, err := reader.ReadString('\n')
		if err != nil || line != want+"\r\n" {
			t.Fatalf("got %q, want %q: %v", line, want, err)
		}
	}
	write(":s 005 me MONITOR=5 WHOX :supported")
	write(":s 001 me :welcome")
	read("MONITOR + bob")
	write(":me!user@host JOIN #go")
	read("WHO #go %tcuhnfa,152")
	write(":s 730 me :bob!user@host")
	for {
		select {
		case event := <-events:
			if event.Err != nil {
				t.Fatal(event.Err)
			}
			if event.Message.Command == "730" {
				return
			}
		case <-time.After(3 * time.Second):
			t.Fatal("presence event not delivered")
		}
	}
}
