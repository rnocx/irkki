package irc

import (
	"bufio"
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

func TestServerErrorEndsConnectionImmediately(t *testing.T) {
	client, server := net.Pipe()
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := &Client{conn: client}
	events := make(chan Event, 4)
	go c.Run(ctx, events)
	if _, err := server.Write([]byte("ERROR :Closing link: connection reset\r\n")); err != nil {
		t.Fatal(err)
	}
	select {
	case event := <-events:
		if event.Err == nil || !strings.Contains(event.Err.Error(), "Closing link") {
			t.Fatal("server ERROR did not terminate the session", event)
		}
	case <-time.After(time.Second):
		t.Fatal("server ERROR was ignored")
	}
	select {
	case _, ok := <-events:
		if ok {
			t.Fatal("session continued after ERROR")
		}
	case <-time.After(time.Second):
		t.Fatal("session did not end after ERROR")
	}
}

func TestIRCHeartbeatDetectsSilentConnection(t *testing.T) {
	for _, responds := range []bool{false, true} {
		t.Run(map[bool]string{false: "silent", true: "responsive"}[responds], func(t *testing.T) {
			client, server := net.Pipe()
			defer server.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			c := &Client{conn: client, heartbeatInterval: 20 * time.Millisecond, heartbeatTimeout: 150 * time.Millisecond}
			events := make(chan Event, 16)
			go c.Run(ctx, events)
			server.SetDeadline(time.Now().Add(time.Second))
			server.Write([]byte(":s 001 me :welcome\r\n"))
			if event := <-events; event.Message.Command != "001" {
				t.Fatal(event)
			}
			reader := bufio.NewReader(server)
			for i := 0; i < 8; i++ {
				line, err := reader.ReadString('\n')
				if err != nil {
					t.Fatal(err)
				}
				if !strings.HasPrefix(line, "PING :irkki-") {
					t.Fatal(line)
				}
				if !responds {
					break
				}
				server.Write([]byte(":s PONG s :" + strings.TrimSpace(strings.TrimPrefix(line, "PING :")) + "\r\n"))
			}
			if responds {
				select {
				case e := <-events:
					t.Fatal("heartbeat leaked as chat or failed", e)
				case <-time.After(25 * time.Millisecond):
					stats := c.LinkStats()
					if stats.LastReply.IsZero() || len(stats.Samples) == 0 || stats.Samples[0].Missed {
						t.Fatal("missing reply sample", stats)
					}
					if c.Latency() <= 0 {
						t.Fatal("missing heartbeat latency")
					}
				}
				cancel()
			} else {
				select {
				case e := <-events:
					if e.Err == nil {
						t.Fatal("missing idle timeout", e)
					}
					stats := c.LinkStats()
					if len(stats.Samples) == 0 || !stats.Samples[0].Missed {
						t.Fatal("missing timeout sample", stats)
					}
				case <-ctx.Done():
					t.Fatal("silent connection never timed out")
				}
			}
		})
	}
}
