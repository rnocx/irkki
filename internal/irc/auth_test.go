package irc

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"net"
	"strings"
	"testing"
	"time"
)

func TestSASLRegistration(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	b.SetDeadline(time.Now().Add(3 * time.Second))
	c := &Client{conn: a}
	done := make(chan error, 1)
	go func() {
		done <- c.register(Config{Nick: "nick", User: "user", RealName: "Test", SASLUser: "account", SASLPassword: "secret"})
	}()
	r := bufio.NewReader(b)
	read := func(want string) {
		t.Helper()
		line, err := r.ReadString('\n')
		if err != nil || line != want+"\r\n" {
			t.Fatalf("got %q want %q %v", line, want, err)
		}
	}
	read("CAP LS 302")
	read("NICK nick")
	read("USER user 0 * :Test")
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events := make(chan Event, 8)
	go c.Run(ctx, events)
	write := func(s string) {
		t.Helper()
		if _, err := b.Write([]byte(s + "\r\n")); err != nil {
			t.Fatal(err)
		}
	}
	write(":server CAP nick LS * :multi-prefix")
	write(":server CAP nick LS :sasl=PLAIN,EXTERNAL")
	read("CAP REQ :multi-prefix sasl")
	write(":server CAP nick ACK :multi-prefix sasl")
	read("AUTHENTICATE PLAIN")
	write("AUTHENTICATE +")
	read("AUTHENTICATE " + base64.StdEncoding.EncodeToString([]byte("\x00account\x00secret")))
	write(":server 903 nick :success")
	read("CAP END")
	write(":server 001 nick :welcome")
	select {
	case e := <-events:
		if e.Err != nil || e.Message.Command != "001" {
			t.Fatal(e)
		}
	case <-time.After(time.Second):
		t.Fatal("registration never completed")
	}
}
func TestSASLRejectionDoesNotRegisterAnonymously(t *testing.T) {
	for _, line := range []string{":s CAP n LS :multi-prefix", ":s 904 n :bad password", ":s 001 n :welcome"} {
		t.Run(line, func(t *testing.T) {
			a, b := net.Pipe()
			defer b.Close()
			c := &Client{conn: a, auth: &authState{user: "u", password: "secret"}}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			events := make(chan Event, 2)
			go c.Run(ctx, events)
			b.Write([]byte(line + "\r\n"))
			select {
			case e := <-events:
				var auth *AuthError
				if !errors.As(e.Err, &auth) {
					t.Fatalf("not a permanent auth failure: %+v", e)
				}
			case <-time.After(time.Second):
				t.Fatal("failure not reported")
			}
		})
	}
}
func TestSASLExactChunkBoundary(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	b.SetDeadline(time.Now().Add(time.Second))
	c := &Client{conn: a, auth: &authState{user: "u", password: strings.Repeat("p", 297), requested: true}}
	done := make(chan error, 1)
	go func() { _, err := c.authMessage(Message{Command: "AUTHENTICATE", Params: []string{"+"}}); done <- err }()
	r := bufio.NewReader(b)
	first, err := r.ReadString('\n')
	if err != nil || len(strings.TrimSpace(strings.TrimPrefix(first, "AUTHENTICATE "))) != 400 {
		t.Fatal(first, err)
	}
	second, _ := r.ReadString('\n')
	if second != "AUTHENTICATE +\r\n" {
		t.Fatal(second)
	}
	if err = <-done; err != nil {
		t.Fatal(err)
	}
}
