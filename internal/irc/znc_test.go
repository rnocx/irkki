package irc

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

func TestZNCPassRejectionStopsReconnect(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	b.SetDeadline(time.Now().Add(2 * time.Second))
	c := &Client{conn: a, config: Config{Bouncer: "znc"}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events := make(chan Event, 2)
	go c.Run(ctx, events)
	b.Write([]byte(":znc 464 nick :Invalid Password\r\n"))
	select {
	case e := <-events:
		var auth *AuthError
		if !errors.As(e.Err, &auth) {
			t.Fatal(e)
		}
	case <-time.After(time.Second):
		t.Fatal("authentication error not delivered")
	}
}
