//go:build (libotr || libotrng) && cgo

package irc

import (
	"io"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/otr"
)

type otrWire struct {
	sync.Mutex
	lines []string
	at    []time.Time
}

func (w *otrWire) Write(b []byte) (int, error) {
	w.Lock()
	defer w.Unlock()
	w.lines = append(w.lines, string(b))
	w.at = append(w.at, time.Now())
	return len(b), nil
}
func (*otrWire) Read([]byte) (int, error)         { return 0, io.EOF }
func (*otrWire) Close() error                     { return nil }
func (*otrWire) LocalAddr() net.Addr              { return nil }
func (*otrWire) RemoteAddr() net.Addr             { return nil }
func (*otrWire) SetDeadline(time.Time) error      { return nil }
func (*otrWire) SetReadDeadline(time.Time) error  { return nil }
func (*otrWire) SetWriteDeadline(time.Time) error { return nil }
func (w *otrWire) take() []string {
	w.Lock()
	defer w.Unlock()
	lines := w.lines
	w.lines = nil
	return lines
}
func TestOTRClientEncryptsBeforeWireAndDecryptsBeforeScripts(t *testing.T) {
	wa, wb := &otrWire{}, &otrWire{}
	a := &Client{conn: wa, nick: "alice", config: Config{User: "alice"}, otr: otr.New(filepath.Join(t.TempDir(), "account"), "alice")}
	b := &Client{conn: wb, nick: "bob", config: Config{User: "bob"}, otr: otr.New(filepath.Join(t.TempDir(), "account"), "bob")}
	defer a.Close()
	defer b.Close()
	for _, x := range []struct {
		c    *Client
		peer string
	}{{a, "bob"}, {b, "alice"}} {
		if _, err := x.c.OTRControl(x.peer, "start", ""); err != nil {
			t.Fatal(err)
		}
	}
	var received []string
	pump := func() {
		for i := 0; i < 100; i++ {
			count := 0
			for _, x := range []struct {
				w    *otrWire
				src  string
				dest *Client
			}{{wa, "alice", b}, {wb, "bob", a}} {
				for _, line := range x.w.take() {
					count++
					if strings.Contains(line, "wire secret") || len(line) > 512 {
						t.Fatalf("invalid encrypted wire: %q", line)
					}
					m, err := Parse(strings.TrimSuffix(line, "\r\n"))
					if err != nil {
						t.Fatal(err)
					}
					m.Prefix = x.src + "!u@host"
					out, _, drop := x.dest.receiveOTR(m)
					if !drop {
						received = append(received, out.Params[1]+"|"+out.Tags[otr.LockTag])
					}
				}
			}
			if count == 0 {
				return
			}
		}
		t.Fatal("handshake did not converge")
	}
	pump()
	for _, x := range []struct {
		c    *Client
		peer string
	}{{a, "bob"}, {b, "alice"}} {
		notices, err := x.c.OTRControl(x.peer, "status", "")
		if err != nil {
			t.Fatal(err)
		}
		fp := ""
		for _, line := range notices {
			if _, part, ok := strings.Cut(line, "peer fingerprint: "); ok {
				fp = part
			}
		}
		if fp == "" {
			t.Fatal("handshake did not produce fingerprint")
		}
		if _, err = x.c.OTRControl(x.peer, "verify", fp); err != nil {
			t.Fatal(err)
		}
	}
	if echo, err := a.SendChat("bob", "wire secret", false); err != nil || echo {
		t.Fatalf("encrypted send: echo=%v err=%v", echo, err)
	}
	pump()
	if len(received) != 1 || received[0] != "wire secret|verified" {
		t.Fatalf("wrong plaintext: %q", received)
	}
	if err := b.Action("alice", "wire secret action"); err != nil {
		t.Fatal(err)
	}
	pump()
	if len(received) != 2 || received[1] != "\x01ACTION wire secret action\x01|verified" {
		t.Fatalf("wrong action: %q", received)
	}
}

func TestOTRProtocolFramesArePaced(t *testing.T) {
	w := &otrWire{}
	c := &Client{conn: w, nick: "alice", otrWireEvery: 10 * time.Millisecond}
	for i := 0; i < 3; i++ {
		if err := c.writeOTR("bob", "?OTRv34?"); err != nil {
			t.Fatal(err)
		}
	}
	if len(w.at) != 3 {
		t.Fatal("wrong frame count")
	}
	for i := 1; i < len(w.at); i++ {
		if w.at[i].Sub(w.at[i-1]) < c.otrWireEvery {
			t.Fatal("OTR frames bypassed flood pacing")
		}
	}
}
