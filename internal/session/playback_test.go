package session

import (
	"bufio"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
)

// playbackFake is a ZNC network with a playback module: it keeps lines and
// replays the ones newer than the time PLAY asks for. It offers no
// echo-message, and unlike the real module it replays in one batch per peer.
type playbackFake struct {
	ln   net.Listener
	mu   sync.Mutex
	conn net.Conn
	kept []keptLine
	play []string // the PLAY arguments received, one per connection
	// hold keeps back the PONG that ends a replay.
	hold bool
	done int // replays ended
}

type keptLine struct {
	at         time.Time
	peer, line string // line is without tags
}

func newPlaybackFake(t *testing.T) *playbackFake {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	f := &playbackFake{ln: ln}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go f.serve(conn)
		}
	}()
	return f
}

func (f *playbackFake) keep(at time.Time, peer, line string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.kept = append(f.kept, keptLine{at, peer, line})
}

func serverTag(at time.Time) string { return at.UTC().Format("2006-01-02T15:04:05.000Z") }

func (f *playbackFake) serve(conn net.Conn) {
	defer conn.Close()
	send := func(s string) { conn.Write([]byte(s + "\r\n")) }
	sc := bufio.NewScanner(conn)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "CAP LS"):
			send(":irc.znc.in CAP * LS :batch server-time znc.in/self-message znc.in/playback")
		case strings.HasPrefix(line, "CAP REQ :"):
			send(":irc.znc.in CAP tester ACK :" + strings.TrimPrefix(line, "CAP REQ :"))
		case line == "CAP END":
			send(":irc.znc.in 001 tester :Welcome")
		case strings.HasPrefix(line, "PRIVMSG *playback :PLAY * "):
			arg := strings.TrimPrefix(line, "PRIVMSG *playback :PLAY * ")
			from, _ := strconv.ParseFloat(arg, 64)
			f.mu.Lock()
			f.play = append(f.play, arg)
			f.conn = conn
			kept := append([]keptLine(nil), f.kept...)
			f.mu.Unlock()
			peers := map[string]bool{}
			for _, k := range kept {
				if peers[k.peer] {
					continue
				}
				peers[k.peer] = true
				var out []string
				for _, l := range kept {
					if l.peer == k.peer && float64(l.at.UnixMilli())/1000 > from+0.0005 {
						out = append(out, "@batch=p;time="+serverTag(l.at)+" "+l.line)
					}
				}
				if len(out) == 0 {
					continue
				}
				send(":irc.znc.in BATCH +p znc.in/playback " + k.peer)
				for _, l := range out {
					send(l)
				}
				send(":irc.znc.in BATCH -p")
			}
		case strings.HasPrefix(line, "PING :"):
			f.mu.Lock()
			hold := f.hold && strings.Contains(line, "playback")
			done := 0
			if !hold && strings.Contains(line, "playback") {
				f.done++
				done = f.done
			}
			f.mu.Unlock()
			if !hold {
				send(":irc.znc.in PONG irc.znc.in " + strings.TrimPrefix(line, "PING :"))
			}
			if done > 0 {
				// Lets a test see that the client has read past the PONG.
				send(fmt.Sprintf(":irc.znc.in 332 tester #end :%d", done))
			}
		}
	}
}

func (f *playbackFake) plays() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.play...)
}

func (f *playbackFake) profile() core.Profile {
	return core.Profile{ID: "z", Name: "Z", Address: f.ln.Addr().String(), Nick: "tester", SASLUser: "u",
		Bouncer: "znc", NetworkID: "libera", DisableTLS: true, Reconnect: true}
}

func connectPlayback(t *testing.T, m *Manager, f *playbackFake) *Network {
	t.Helper()
	m.Lock()
	n := m.Connect(f.profile(), "secret", "")
	m.Unlock()
	return n
}

// replayEnded reports whether the client has handled the end of the nth replay.
func replayEnded(n *Network, nth int) bool {
	return n.State.Buffer("#end").Topic == strconv.Itoa(nth)
}

// reconnect drops the session and waits for the next replay to end.
func reconnect(t *testing.T, m *Manager, n *Network, f *playbackFake) {
	t.Helper()
	f.mu.Lock()
	next := f.done + 1
	f.mu.Unlock()
	m.Lock()
	n.Reconnect()
	m.Unlock()
	waitFor(t, m, "next replay", func() bool { return replayEnded(n, next) })
}

var playT0 = time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)

func TestZNCPlaybackAsksSinceTheLastLineSeen(t *testing.T) {
	f := newPlaybackFake(t)
	f.keep(playT0, "bob", ":bob!b@h PRIVMSG tester :one")
	f.keep(playT0.Add(1500*time.Millisecond), "bob", ":bob!b@h PRIVMSG tester :two")
	m := NewManager()
	t.Cleanup(m.Shutdown)
	n := connectPlayback(t, m, f)
	waitFor(t, m, "replay", func() bool { return len(n.State.Buffer("bob").Entries) == 2 && replayEnded(n, 1) })
	f.keep(playT0.Add(time.Hour), "bob", ":bob!b@h PRIVMSG tester :three")
	reconnect(t, m, n, f)
	want := []string{"0", "1772359201.500"}
	if got := f.plays(); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("PLAY arguments = %v, want %v", got, want)
	}
	m.Lock()
	defer m.Unlock()
	if got := entries(n, "bob"); got != "<bob> one|<bob> two|<bob> three" {
		t.Errorf("conversation = %q", got)
	}
}

func TestZNCPlaybackMarkWaitsForTheWholeReplay(t *testing.T) {
	f := newPlaybackFake(t)
	f.keep(playT0, "bob", ":bob!b@h PRIVMSG tester :one")
	f.hold = true // the connection drops before the replay ends
	m := NewManager()
	t.Cleanup(m.Shutdown)
	n := connectPlayback(t, m, f)
	waitFor(t, m, "replay", func() bool { return len(n.State.Buffer("bob").Entries) == 1 })
	m.Lock()
	n.Reconnect()
	m.Unlock()
	waitFor(t, m, "second request", func() bool { return len(f.plays()) == 2 })
	if got := f.plays()[1]; got != "0" {
		t.Errorf("after an unfinished replay PLAY asked from %s, want 0", got)
	}
}

func TestZNCPlaybackMarkSurvivesARestart(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	f := newPlaybackFake(t)
	f.keep(playT0, "bob", ":bob!b@h PRIVMSG tester :one")
	first := NewManager()
	first.Persist = true
	n := connectPlayback(t, first, f)
	waitFor(t, first, "replay", func() bool { return len(n.State.Buffer("bob").Entries) == 1 && replayEnded(n, 1) })
	first.Shutdown()

	m := NewManager()
	m.Persist = true
	t.Cleanup(m.Shutdown)
	n = connectPlayback(t, m, f)
	waitFor(t, m, "second replay", func() bool { return replayEnded(n, 2) })
	if got := f.plays()[1]; got != "1772359200.000" {
		t.Errorf("after a restart PLAY asked from %s", got)
	}
	// Another login on the same profile knows nothing of that mark.
	m.Lock()
	p := f.profile()
	p.SASLUser = "someone-else"
	m.Connect(p, "secret", "")
	m.Unlock()
	waitFor(t, m, "third replay", func() bool { return len(f.plays()) == 3 })
	if got := f.plays()[2]; got != "0" {
		t.Errorf("another login asked from %s", got)
	}
}

func TestZNCPlaybackDoesNotRepeatOurOwnLines(t *testing.T) {
	long := strings.Repeat("a", 300) + strings.Repeat("b", 100)
	f := newPlaybackFake(t)
	f.keep(playT0, "bob", ":bob!b@h PRIVMSG tester :hi")
	m := NewManager()
	t.Cleanup(m.Shutdown)
	n := connectPlayback(t, m, f)
	waitFor(t, m, "replay", func() bool { return len(n.State.Buffer("bob").Entries) == 1 && replayEnded(n, 1) })
	// Lines sent from here are shown at once, with our clock and no id. ZNC
	// keeps them with its own clock, a long one in two parts.
	sent := time.Now()
	m.Lock()
	b := n.State.Buffer("bob")
	b.Add(core.Entry{Text: "<tester> ok", At: sent})
	b.Add(core.Entry{Text: "* tester waves", At: sent.Add(time.Millisecond)})
	b.Add(core.Entry{Text: "<tester> " + long, At: sent.Add(2 * time.Millisecond)})
	m.Unlock()
	f.keep(sent.Add(2*time.Second), "bob", ":tester!t@h PRIVMSG bob :ok")
	f.keep(sent.Add(2*time.Second+time.Millisecond), "bob", ":tester!t@h PRIVMSG bob :\x01ACTION waves\x01")
	f.keep(sent.Add(2*time.Second+2*time.Millisecond), "bob", ":tester!t@h PRIVMSG bob :"+long[:300])
	f.keep(sent.Add(2*time.Second+3*time.Millisecond), "bob", ":tester!t@h PRIVMSG bob :"+long[300:])
	// The same words again, from another device: a line of its own.
	f.keep(sent.Add(20*time.Second), "bob", ":tester!t@h PRIVMSG bob :ok")
	// The connection drops before the replay ends, so it all comes again.
	f.mu.Lock()
	f.hold = true
	f.mu.Unlock()
	m.Lock()
	n.Reconnect()
	m.Unlock()
	waitFor(t, m, "cut-off replay", func() bool { return len(n.State.Buffer("bob").Entries) >= 5 })
	f.mu.Lock()
	f.hold = false
	f.mu.Unlock()
	reconnect(t, m, n, f)
	if got := f.plays(); got[len(got)-1] != got[len(got)-2] {
		t.Errorf("the cut-off replay moved the mark: %v", got)
	}
	want := "<bob> hi|<tester> ok|* tester waves|<tester> " + long + "|<tester> ok"
	check := func() {
		t.Helper()
		m.Lock()
		defer m.Unlock()
		if got := entries(n, "bob"); got != want {
			t.Errorf("conversation = %q, want %q", got, want)
		}
	}
	check()
}

func TestZNCPlaybackOfAQuietBufferIsNotAGap(t *testing.T) {
	f := newPlaybackFake(t)
	f.keep(playT0, "bob", ":bob!b@h PRIVMSG tester :one")
	m := NewManager()
	t.Cleanup(m.Shutdown)
	n := connectPlayback(t, m, f)
	waitFor(t, m, "replay", func() bool { return len(n.State.Buffer("bob").Entries) == 1 && replayEnded(n, 1) })
	m.Lock()
	gen := n.Gen
	n.lost(gen, net.ErrClosed)
	n.Reconnect()
	m.Unlock()
	waitFor(t, m, "second replay", func() bool { return replayEnded(n, 2) })
	m.Lock()
	defer m.Unlock()
	if tg := n.Recovery.Targets["bob"]; tg == nil || tg.Waiting || tg.Missing {
		t.Errorf("bob: %+v", tg)
	}
}
