package irc

import (
	"bufio"
	"context"
	"errors"
	"net"
	"testing"
)

func TestPlainTransportAndNoDirectFallback(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	lines := make(chan string, 3)
	go func() {
		r := bufio.NewReader(b)
		for i := 0; i < 3; i++ {
			line, e := r.ReadString('\n')
			if e != nil {
				return
			}
			lines <- line
		}
	}()
	cfg := Config{Address: "not-a-real-endpoint.invalid:6667", Nick: "me", User: "me", RealName: "Test", Plain: true, DialContext: func(context.Context, string, string) (net.Conn, error) { return a, nil }}
	c, err := Connect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if got := <-lines; got != "CAP LS 302\r\n" {
		t.Fatal("plain transport tried TLS", got)
	}
	sentinel := errors.New("tunnel failed")
	calls := 0
	cfg.DialContext = func(context.Context, string, string) (net.Conn, error) { calls++; return nil, sentinel }
	if _, err = Connect(context.Background(), cfg); !errors.Is(err, sentinel) || calls != 1 {
		t.Fatal("failed tunnel fell back to direct", err, calls)
	}
}
