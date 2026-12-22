//go:build libotr && cgo

package injected

import (
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/otr"
)

// account is one Irkki on its own fake Injected server, connected and synced
// the way a real one is.
type account struct {
	nick string
	f    *fakeInjected
	c    *Client
	w    *frontend
	// outbox keeps what this account sent, in order, for delivery.
	outbox chan map[string]any
	mu     sync.Mutex
	wire   []string
}

func (a *account) sent() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.wire)
}

// injectedPair connects "alice" and "bob". What one POSTs to /messages reaches
// the other as a server-sent event: chat as a message event, and OTR or Signal
// frames as the raw line, which is the only place the API puts them.
func injectedPair(t *testing.T) (alice, bob *account) {
	t.Helper()
	side := func(nick, other string) *account {
		f := newFake(t, false)
		a := &account{nick: nick, f: f, outbox: make(chan map[string]any, 4096)}
		f.nick, f.queries = nick, []string{other}
		f.history = map[string][]fakeMessage{other: {{time.Now().UnixMilli() - 1000, "privmsg", other, "hi"}}}
		return a
	}
	alice, bob = side("alice", "bob"), side("bob", "alice")
	for from, to := range map[*account]*account{alice: bob, bob: alice} {
		from.f.posted = func(path string, body map[string]any) {
			select {
			case from.outbox <- map[string]any{"path": path, "body": body}:
			default:
				t.Error("outbox full")
			}
		}
		done := t.Context().Done()
		go func() {
			for {
				select {
				case <-done:
					return
				case m := <-from.outbox:
					deliver(from, to, m["path"].(string), m["body"].(map[string]any))
				}
			}
		}()
	}
	alice.c, alice.w = startFake(t, alice.f)
	bob.c, bob.w = startFake(t, bob.f)
	for _, a := range []*account{alice, bob} {
		other := a.f.queries[0]
		eventually(t, a.nick+" seeing the conversation with "+other, func() bool { return a.w.buffer(other).ID != 0 })
	}
	return alice, bob
}

func deliver(from, to *account, path string, body map[string]any) {
	if line, ok := body["line"].(string); ok && strings.HasSuffix(path, "/raw") && strings.HasPrefix(line, "USERHOST ") {
		from.f.emit("raw", map[string]any{"command": "302", "line": ":srv 302 " + from.nick + " :" + from.nick + "=+" + from.nick + "@" + from.nick + ".example"})
		return
	}
	text, ok := body["text"].(string)
	if !ok || !strings.HasSuffix(path, "/messages") {
		return
	}
	from.mu.Lock()
	from.wire = append(from.wire, text)
	from.mu.Unlock()
	if otr.IsFrame(text) {
		to.f.emit("raw", map[string]any{"command": "PRIVMSG", "params": []string{to.nick, text},
			"line": ":" + from.nick + "!" + from.nick + "@" + from.nick + ".example PRIVMSG " + to.nick + " :" + text})
		return
	}
	message, _ := json.Marshal(text)
	to.f.emit("message", map[string]any{"channel": from.nick, "nick": from.nick, "message": json.RawMessage(message)})
}

// talkEncrypted drives a whole conversation with proto ("" for OTR), with
// starter sending the request, as a window would drive it: controls and the
// session state by buffer id.
func talkEncrypted(t *testing.T, proto, prefix string, aliceStarts bool) {
	alice, bob := injectedPair(t)
	toBob, toAlice := alice.w.buffer("bob").ID, bob.w.buffer("alice").ID
	starter, startBuffer := alice, toBob
	if !aliceStarts {
		starter, startBuffer = bob, toAlice
	}
	starter.c.OTRRequire(startBuffer)
	if _, err := starter.c.OTRControl(startBuffer, "start", proto); err != nil {
		t.Fatal(err)
	}
	wait := func(what string, ok func() bool) {
		t.Helper()
		for until := time.Now().Add(90 * time.Second); !ok(); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(until) {
				t.Fatalf("timed out waiting for %s\nalice: %q\nbob: %q", what, alice.w.text("bob"), bob.w.text("alice"))
			}
		}
	}
	wait("the request", func() bool { return len(starter.sent()) > 0 })
	if first := starter.sent()[0]; !strings.HasPrefix(first, prefix) {
		t.Fatalf("the request = %q, want a %s frame", first, prefix)
	}
	states := func(want otr.Lock) func() bool {
		return func() bool {
			a, aok := alice.c.OTRSession(toBob)
			b, bok := bob.c.OTRSession(toAlice)
			return aok && bok && a == want && b == want
		}
	}
	wait("an unverified session on both sides", states(otr.LockUnverified))
	// Nothing goes out until each has checked the other.
	if err := alice.c.Input(toBob, "too early"); err == nil {
		t.Fatal("sent before the fingerprint was verified")
	}
	for _, side := range []struct {
		a    *account
		peer string
	}{{alice, "bob"}, {bob, "alice"}} {
		id := side.a.w.buffer(side.peer).ID
		notices, err := side.a.c.OTRControl(id, "status", "")
		if err != nil || !strings.Contains(strings.Join(notices, " "), "UNVERIFIED") {
			t.Fatalf("status = %q, %v", notices, err)
		}
		if _, err := side.a.c.OTRControl(id, "trust", ""); err != nil {
			t.Fatal(err)
		}
	}
	wait("a verified session on both sides", states(otr.LockVerified))
	for _, m := range []struct {
		from, to *account
		send     func() error
		text     string
		peer     string
	}{
		{alice, bob, func() error { return alice.c.Input(toBob, "meet at the usual place") }, "meet at the usual place", "alice"},
		{bob, alice, func() error { return bob.c.Input(toAlice, "see you there") }, "see you there", "bob"},
	} {
		if err := m.send(); err != nil {
			t.Fatal(err)
		}
		wait(m.text, func() bool { return slices.Contains(m.to.w.text(m.peer), m.text) })
		m.to.w.mu.Lock()
		for _, line := range m.to.w.lines[m.to.w.buffers[m.peer].ID] {
			if line.Message == m.text && otr.LockFromLineTags(line.Tags) != otr.LockVerified {
				t.Errorf("%q arrived with tags %v", m.text, line.Tags)
			}
		}
		m.to.w.mu.Unlock()
	}
	for _, a := range []*account{alice, bob} {
		for _, frame := range a.sent() {
			if !otr.IsFrame(frame) {
				t.Errorf("%s put non-ciphertext on the wire: %q", a.nick, frame)
			}
		}
	}
}

func TestOTRInjectedStartedByUs(t *testing.T)   { talkEncrypted(t, "", "?OTR", true) }
func TestOTRInjectedStartedByPeer(t *testing.T) { talkEncrypted(t, "", "?OTR", false) }
