//go:build integration

package bouncertest

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"testing"
)

// Peer returns the port of an IRC server that greets clients joining #go.
func Peer(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	port := ln.Addr().(*net.TCPAddr).Port
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		sc := bufio.NewScanner(c)
		for sc.Scan() {
			line := sc.Text()
			switch {
			case strings.HasPrefix(line, "CAP LS"):
				fmt.Fprint(c, ":irc.test CAP * LS :\r\n")
			case strings.HasPrefix(line, "USER "):
				fmt.Fprint(c, ":irc.test 001 tester :Welcome\r\n:irc.test 422 tester :No MOTD\r\n")
			case strings.HasPrefix(line, "PING "):
				fmt.Fprint(c, ":irc.test PONG irc.test "+line[5:]+"\r\n")
			case strings.HasPrefix(line, "JOIN #go"):
				fmt.Fprint(c, ":tester!t@h JOIN #go\r\n:irc.test 353 tester = #go :tester bob\r\n:irc.test 366 tester #go :end\r\n:bob!b@h PRIVMSG #go :hello from upstream\r\n")
			}
		}
	}()
	return port
}
