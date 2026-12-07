package irc

import (
	"bufio"
	"context"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	for _, tc := range []struct{ line, cmd, last string }{{":nick!u@host PRIVMSG #go :hello world", "PRIVMSG", "hello world"}, {"PING :server", "PING", "server"}, {"@time=now :s 001 n :Welcome", "001", "Welcome"}} {
		m, e := Parse(tc.line)
		if e != nil || m.Command != tc.cmd || len(m.Params) == 0 || m.Params[len(m.Params)-1] != tc.last {
			t.Fatalf("%+v %v", m, e)
		}
	}
	if _, e := Parse(""); e == nil {
		t.Fatal("empty accepted")
	}
}
func TestWireAndCancellation(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	b.SetDeadline(time.Now().Add(3 * time.Second))
	c := &Client{conn: a}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events := make(chan Event, 2)
	go c.Run(ctx, events)
	done := make(chan error, 1)
	go func() { _, e := b.Write([]byte("PING :token\r\n:alice!u@h PRIVMSG #go :hello\r\n")); done <- e }()
	r := bufio.NewReader(b)
	line, e := r.ReadString('\n')
	if e != nil || line != "PONG :token\r\n" {
		t.Fatalf("%q %v", line, e)
	}
	if e = <-done; e != nil {
		t.Fatal(e)
	}
	select {
	case e := <-events:
		if e.Message.Command != "PRIVMSG" {
			t.Fatal(e)
		}
	case <-time.After(time.Second):
		t.Fatal("missing event")
	}
	for _, tc := range []struct {
		call func() error
		want string
	}{{func() error { return c.Join("#go") }, "JOIN #go\r\n"}, {func() error { return c.JoinKey("#go", "s3cret") }, "JOIN #go s3cret\r\n"}, {func() error { return c.JoinKey("#a,#b", "k1,k2") }, "JOIN #a,#b k1,k2\r\n"}, {func() error { return c.JoinKey("#go", "") }, "JOIN #go\r\n"}, {func() error { return c.Privmsg("#go", "hello") }, "PRIVMSG #go :hello\r\n"}} {
		go func() { done <- tc.call() }()
		line, e = r.ReadString('\n')
		if e != nil || line != tc.want {
			t.Fatalf("%q %v", line, e)
		}
		if e = <-done; e != nil {
			t.Fatal(e)
		}
	}
	cancel()
	select {
	case _, ok := <-events:
		if ok {
			t.Fatal("unexpected event")
		}
	case <-time.After(time.Second):
		t.Fatal("cancel hung")
	}
}
func TestRejectInjection(t *testing.T) {
	c := &Client{}
	for _, f := range []func() error{func() error { return c.Join("") }, func() error { return c.Join("#x\r\nQUIT") }, func() error { return c.Privmsg("#x", "hello\r\nQUIT") }, func() error { return c.write(strings.Repeat("x", 511)) }} {
		if f() == nil {
			t.Fatal("unsafe line accepted")
		}
	}
}
func TestInvalidRegistration(t *testing.T) {
	_, e := Connect(context.Background(), Config{Address: "localhost:6697", Nick: "bad\nQUIT", User: "user"})
	if e == nil {
		t.Fatal("invalid identity accepted")
	}
}
func TestBlockedDeliveryCancels(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	c := &Client{conn: a}
	ctx, cancel := context.WithCancel(context.Background())
	events := make(chan Event)
	go c.Run(ctx, events)
	b.Write([]byte(":s NOTICE n :hello\r\n"))
	cancel()
	select {
	case <-events:
	case <-time.After(time.Second):
		t.Fatal("delivery hung")
	}
}

func TestRegistration(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	b.SetDeadline(time.Now().Add(time.Second))
	c := &Client{conn: a}
	done := make(chan error, 1)
	go func() { done <- c.register(Config{Nick: "tester", User: "user", RealName: "Test User"}) }()
	r := bufio.NewReader(b)
	for _, want := range []string{"CAP LS 302\r\n", "NICK tester\r\n", "USER user 0 * :Test User\r\n"} {
		line, err := r.ReadString('\n')
		if err != nil || line != want {
			t.Fatalf("%q %v", line, err)
		}
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestTLSRejectsUntrustedCertificate(t *testing.T) {
	s := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	s.Config.ErrorLog = log.New(io.Discard, "", 0)
	s.StartTLS()
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	c, err := Connect(ctx, Config{Address: s.Listener.Addr().String(), Nick: "tester", User: "tester", RealName: "Test"})
	if err == nil {
		c.Close()
		t.Fatal("untrusted TLS certificate accepted")
	}
	if !strings.Contains(err.Error(), "certificate") {
		t.Fatalf("expected certificate error: %v", err)
	}
}

func TestJoinKeyRejectsUnsafeKeys(t *testing.T) {
	c := &Client{}
	for _, key := range []string{"two words", "a\r\nQUIT", "nul\x00"} {
		if err := c.JoinKey("#go", key); err == nil {
			t.Errorf("key %q accepted", key)
		}
	}
	if err := c.JoinKey("go", "k"); err == nil {
		t.Error("channel without a prefix accepted")
	}
}
