//go:build libotr && cgo

package injected

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/otr"
)

// crossNet is a one-server IRC network with two people on it: "direct", an
// Irkki on a plain IRC connection, and "inj", an Irkki behind the Injected API.
// It carries a PRIVMSG from either to the other the way a real server would.
type crossNet struct {
	t        *testing.T
	srv      net.Conn // the server's end of direct's connection
	wmu      sync.Mutex
	inj      *Client
	mu       sync.Mutex
	frames   []string
	userhost int
}

func (n *crossNet) toDirect(line string) {
	n.wmu.Lock()
	defer n.wmu.Unlock()
	_, _ = io.WriteString(n.srv, line+"\r\n")
}

func (n *crossNet) serve() {
	sc := bufio.NewScanner(n.srv)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "CAP LS"):
			n.toDirect(":srv CAP * LS :")
		case strings.HasPrefix(line, "USER "):
			n.toDirect(":srv 001 direct :Welcome to the network direct!direct@host.example")
		case strings.HasPrefix(line, "PRIVMSG inj :"):
			text := strings.TrimPrefix(line, "PRIVMSG inj :")
			n.mu.Lock()
			n.frames = append(n.frames, text)
			n.mu.Unlock()
			n.inj.mu.Lock()
			n.inj.handle("irc:event:raw", mustJSON(map[string]any{
				"serverId": "net", "command": "PRIVMSG", "params": []string{"inj", text},
				"line": ":direct!direct@host.example PRIVMSG inj :" + text,
			}))
			n.inj.mu.Unlock()
		}
	}
}

func crossSetup(t *testing.T) (*irc.Client, <-chan irc.Event, *Client, *crossNet) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	n := &crossNet{t: t}
	inj := newPeer(t, "inj")
	n.inj = inj
	inj.api = &apiClient{base: "https://inj.example", token: "token", httpClient: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		var m struct{ Target, Text string }
		_ = json.Unmarshal(body, &m)
		if strings.HasSuffix(r.URL.Path, "/raw") {
			var raw struct{ Line string }
			_ = json.Unmarshal(body, &raw)
			if strings.HasPrefix(raw.Line, "USERHOST ") {
				n.mu.Lock()
				n.userhost++
				n.mu.Unlock()
				go func() {
					n.inj.mu.Lock()
					defer n.inj.mu.Unlock()
					n.inj.handle("irc:event:raw", mustJSON(map[string]any{"serverId": "net", "command": "302", "line": ":srv 302 inj :inj=+inj@inj.example"}))
				}()
			}
		}
		if strings.HasSuffix(r.URL.Path, "/messages") && m.Target == "direct" {
			n.mu.Lock()
			n.frames = append(n.frames, m.Text)
			n.mu.Unlock()
			n.toDirect(":inj!inj@inj.example PRIVMSG direct :" + m.Text)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"ok":true}`)), Header: make(http.Header)}, nil
	})}}
	accepted := make(chan net.Conn, 1)
	go func() {
		c, err := ln.Accept()
		if err == nil {
			accepted <- c
		}
	}()
	direct, err := irc.Connect(ctx, irc.Config{
		Address: "irc.example:6667", Plain: true, Nick: "direct", User: "direct", RealName: "direct", OTRAccount: "direct-profile",
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", ln.Addr().String())
		},
		Debugf: func(f string, a ...any) { t.Logf("direct: "+f, a...) },
	})
	if err != nil {
		if errors.Is(err, otr.ErrUnavailable) {
			t.Skip("no OTR engine in this build")
		}
		t.Fatal(err)
	}
	t.Cleanup(func() { direct.Close() })
	n.srv = <-accepted
	go n.serve()
	events := make(chan irc.Event, 4096)
	go direct.Run(ctx, events)
	return direct, events, inj, n
}

// The two Irkki backends have to understand each other: whichever side asks,
// the other accepts without a command, the handshake finishes, and chat
// then reads as encrypted and verified in both directions.
func TestOTRDirectIRCAndInjectedNegotiateEitherWay(t *testing.T) {
	for _, starter := range []string{"direct", "injected"} {
		t.Run(starter+" asks", func(t *testing.T) {
			direct, events, inj, net := crossSetup(t)
			var evMu sync.Mutex
			var seen []string
			var gotMsg []string
			go func() {
				for e := range events {
					evMu.Lock()
					if e.Status != "" {
						seen = append(seen, e.Status)
					}
					if e.Message.Command == "PRIVMSG" && len(e.Message.Params) > 1 {
						gotMsg = append(gotMsg, e.Message.Params[1]+"|"+e.Message.Tags[otr.LockTag])
					}
					evMu.Unlock()
				}
			}()
			toDirect := privateBuffer(inj, "direct")
			// Wait for registration so the direct side knows its hostmask.
			time.Sleep(300 * time.Millisecond)
			if starter == "direct" {
				if _, err := direct.OTRControl("inj", "start", ""); err != nil {
					t.Fatal(err)
				}
			} else {
				inj.OTRRequire(toDirect.wire.ID)
				if _, err := inj.OTRControl(toDirect.wire.ID, "start", ""); err != nil {
					t.Fatal(err)
				}
			}
			// Both headers read the session from the connection, before any
			// chat line exists and whoever asked for it.
			eventually(t, "both sides showing an unverified session", func() bool {
				d, _ := direct.OTRSession("inj")
				i, _ := inj.OTRSession(toDirect.wire.ID)
				return d == otr.LockUnverified && i == otr.LockUnverified
			})
			// Each side compares the fingerprint it was shown, then trusts it.
			trusted := map[string]bool{}
			deadline := time.Now().Add(60 * time.Second)
			for time.Now().Before(deadline) && len(trusted) < 2 {
				time.Sleep(200 * time.Millisecond)
				if !trusted["direct"] {
					if notes, err := direct.OTRControl("inj", "status", ""); err == nil && peerFingerprint.MatchString(strings.Join(notes, " ")) {
						if _, err = direct.OTRControl("inj", "trust", ""); err != nil {
							t.Fatal(err)
						}
						trusted["direct"] = true
					}
				}
				if !trusted["inj"] {
					for _, l := range lines(inj, toDirect) {
						if peerFingerprint.MatchString(l) {
							if _, err := inj.OTRControl(toDirect.wire.ID, "trust", ""); err != nil {
								t.Fatal(err)
							}
							trusted["inj"] = true
							break
						}
					}
				}
			}
			evMu.Lock()
			t.Logf("direct saw: %q", seen)
			evMu.Unlock()
			t.Logf("injected saw: %q", lines(inj, toDirect))
			if len(trusted) < 2 {
				net.mu.Lock()
				t.Fatalf("handshake never gave both sides a fingerprint (trusted=%v, %d frames crossed)", trusted, len(net.frames))
			}
			for name, got := range map[string]func() (otr.Lock, bool){
				"direct":   func() (otr.Lock, bool) { return direct.OTRSession("inj") },
				"injected": func() (otr.Lock, bool) { return inj.OTRSession(toDirect.wire.ID) },
			} {
				if lock, _ := got(); lock != otr.LockVerified {
					t.Fatalf("%s session after trust = %q", name, lock)
				}
			}
			// Chat both ways.
			for until := time.Now().Add(30 * time.Second); time.Now().Before(until); time.Sleep(200 * time.Millisecond) {
				_, _ = direct.SendChat("inj", "hello from direct", false)
				_ = inj.Input(toDirect.wire.ID, "hello from injected")
				got := false
				for i, l := range lines(inj, toDirect) {
					if l == "hello from direct" {
						got = lockOf(inj, toDirect, i) == otr.LockVerified
					}
				}
				evMu.Lock()
				back := false
				for _, m := range gotMsg {
					back = back || m == "hello from injected|"+string(otr.LockVerified)
				}
				evMu.Unlock()
				if got && back {
					// Idle for a while, as people do while reading, then talk again:
					// housekeeping must not have ended either session.
					time.Sleep(4 * time.Second)
					before := len(lines(inj, toDirect))
					if err := inj.Input(toDirect.wire.ID, "second from injected"); err != nil {
						t.Fatalf("injected cannot send after idling: %v", err)
					}
					if _, err := direct.SendChat("inj", "second from direct", false); err != nil {
						t.Fatalf("direct cannot send after idling: %v", err)
					}
					for until := time.Now().Add(20 * time.Second); time.Now().Before(until); time.Sleep(200 * time.Millisecond) {
						for _, l := range lines(inj, toDirect)[before:] {
							if l == "second from direct" {
								return
							}
						}
					}
					t.Fatal("second message never arrived after idling")
				}
			}
			evMu.Lock()
			defer evMu.Unlock()
			t.Fatalf("chat did not arrive verified both ways.\ndirect got: %q\ninjected got: %v", gotMsg, fmt.Sprint(lines(inj, toDirect)))
		})
	}
}
