package session

import (
	"bufio"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
)

// fakeServer is just enough of an IRC server for one client, with IRCv3
// capabilities negotiated so history, read markers and typing can be driven.
type fakeServer struct {
	ln    net.Listener
	caps  string
	mu    sync.Mutex
	lines []string
	conn  net.Conn
	// onLine lets a test answer specific commands.
	onLine func(s *fakeServer, line string)
}

func newFakeServer(t *testing.T, caps string) *fakeServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &fakeServer{ln: ln, caps: caps}
	t.Cleanup(func() { ln.Close() })
	go s.serve()
	return s
}

func (s *fakeServer) send(line string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn != nil {
		s.conn.Write([]byte(line + "\r\n"))
	}
}

func (s *fakeServer) count(prefix string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, l := range s.lines {
		if strings.HasPrefix(l, prefix) {
			n++
		}
	}
	return n
}

func (s *fakeServer) received(prefix string) bool { return s.count(prefix) > 0 }

func (s *fakeServer) serve() {
	conn, err := s.ln.Accept()
	if err != nil {
		return
	}
	s.mu.Lock()
	s.conn = conn
	s.mu.Unlock()
	sc := bufio.NewScanner(conn)
	for sc.Scan() {
		line := sc.Text()
		s.mu.Lock()
		s.lines = append(s.lines, line)
		hook := s.onLine
		s.mu.Unlock()
		switch {
		case strings.HasPrefix(line, "CAP LS"):
			s.send(":irc.test CAP * LS :" + s.caps)
		case strings.HasPrefix(line, "CAP REQ :"):
			s.send(":irc.test CAP tester ACK :" + strings.TrimPrefix(line, "CAP REQ :"))
		case strings.HasPrefix(line, "USER") && s.caps == "":
			s.send(":irc.test 001 tester :Welcome to the test network")
		case line == "CAP END" && s.caps != "":
			s.send(":irc.test 001 tester :Welcome to the test network")
		case strings.HasPrefix(line, "JOIN "):
			ch := strings.TrimPrefix(line, "JOIN ")
			s.send(":tester!t@h JOIN " + ch)
			s.send(":irc.test 353 tester = " + ch + " :@op tester bob")
			s.send(":irc.test 366 tester " + ch + " :End of /NAMES list.")
		case line == "AUTHENTICATE PLAIN":
			s.send("AUTHENTICATE +")
		case strings.HasPrefix(line, "AUTHENTICATE "):
			s.send(":irc.test 903 tester :SASL authentication successful")
		case strings.HasPrefix(line, "PING "):
			s.send(":irc.test PONG irc.test " + strings.TrimPrefix(line, "PING "))
		}
		if hook != nil {
			hook(s, line)
		}
	}
}

func waitFor(t *testing.T, m *Manager, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		m.Lock()
		ok := cond()
		m.Unlock()
		if ok {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func testProfile(srv *fakeServer) core.Profile {
	return core.Profile{ID: "t1", Name: "Test", Address: srv.ln.Addr().String(), Nick: "tester", DisableTLS: true, Channels: []string{"#go"}}
}

func entries(n *Network, buffer string) string {
	var out []string
	for _, e := range n.State.Buffer(buffer).Entries {
		out = append(out, e.Text)
	}
	return strings.Join(out, "|")
}
