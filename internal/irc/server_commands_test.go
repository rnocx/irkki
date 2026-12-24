package irc

import (
	"bufio"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/otr"
)

func TestNoticeDoesNotBypassRequiredOTR(t *testing.T) {
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()
	right.SetDeadline(time.Now().Add(3 * time.Second))
	a := otr.New(filepath.Join(t.TempDir(), "account"), "me")
	a.Require("bob")
	c := &Client{conn: left, otr: a}

	for _, rest := range []string{"bob psst", "BOB psst", "bob@irc.example psst", "bob!u@host psst"} {
		if err := c.ServerCommand("#go", "/notice", rest); err == nil {
			t.Error("sent /notice " + rest)
		}
	}

	// net.Pipe is unbuffered, so the first line read is the first one written.
	done := make(chan error, 1)
	go func() { done <- c.ServerCommand("#go", "/notice", "#go hello all") }()
	got, err := bufio.NewReader(right).ReadString('\n')
	if err != nil || got != "NOTICE #go :hello all\r\n" {
		t.Fatalf("%q %v", got, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
