//go:build !noweb

package relayapi

import (
	"errors"
	"net"
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/webbridge"
)

// Guests print these errors, so none may carry the host's address.
func TestErrorsLeaveOutTheAddress(t *testing.T) {
	f := webbridge.NewFeed()
	defer f.Close()
	cfg := config()
	cfg.Access.Commands = true
	s, err := Start(cfg, f)
	if err != nil {
		t.Fatal(err)
	}
	c, err := Connect(t.Context(), relay.Config{URL: s.URL, Password: password})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	host, port, _ := net.SplitHostPort(strings.TrimPrefix(s.URL, "http://"))
	s.Stop()
	c.http.CloseIdleConnections()
	check := func(what string, err error) {
		t.Helper()
		if err == nil {
			t.Fatal(what, "succeeded")
		}
		if text := err.Error(); strings.Contains(text, host) || strings.Contains(text, port) {
			t.Error(what, text)
		}
	}
	_, err = c.InputReplies(1, "/nick x")
	check("command", err)
	_, err = c.fetchState()
	check("state", err)
	_, err = c.Whois(1, "ann")
	check("whois", err)
	_, err = Connect(t.Context(), relay.Config{URL: s.URL, Password: password})
	check("login", err)
}

// A host that took a command and then lost the answer may have run it.
func TestCutOffReplyIsUncertain(t *testing.T) {
	if !errors.Is(uncertain(errResponse), ErrUncertain) {
		t.Fatal("reported as a definite failure")
	}
}
