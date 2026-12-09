package injected

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/relay"
)

var peerFingerprint = regexp.MustCompile(`peer fingerprint: ((?:[0-9A-F]{8} ?){5,14})`)

// pair joins two clients, "alice" and "bob", so that what one sends through
// the API arrives as a live event on the other.
type pair struct {
	mu   sync.Mutex
	wire []string
}

func (p *pair) record(s string) {
	p.mu.Lock()
	p.wire = append(p.wire, s)
	p.mu.Unlock()
}

func newPeer(t *testing.T, nick string) *Client {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	return &Client{
		ctx: ctx, cancel: cancel, events: make(chan relay.Event, 1024), buffers: map[relay.ID]*buffer{}, keys: map[string]relay.ID{},
		servers: map[string]json.RawMessage{"net": json.RawMessage(`{"name":"Libera"}`)},
		nicks:   map[string]string{"net": nick}, lastseen: map[string]int64{},
	}
}

func (p *pair) connect(from, to *Client, fromNick, toNick string) {
	from.api = &apiClient{base: "https://" + fromNick + ".example", token: "token", httpClient: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		var m struct{ Target, Text string }
		_ = json.Unmarshal(body, &m)
		if strings.HasSuffix(r.URL.Path, "/messages") {
			p.record(m.Text)
			// The API leaves OTR frames out of the message event, so they reach
			// a client only as the raw line the server received.
			to.mu.Lock()
			to.handle("irc:event:raw", mustJSON(map[string]any{
				"serverId": "net", "command": "PRIVMSG", "params": []string{toNick, m.Text},
				"line": ":" + fromNick + "!" + fromNick + "@host PRIVMSG " + toNick + " :" + m.Text,
			}))
			to.mu.Unlock()
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"ok":true}`)), Header: make(http.Header)}, nil
	})}}
}

// With a real OTR engine, two clients negotiate through the Injected API and
// then talk: the server only ever sees ciphertext, the other side reads
// plaintext. Skipped in builds without libotr.
func TestOTRTwoInjectedClientsTalkEncrypted(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	p := &pair{}
	alice, bob := newPeer(t, "alice"), newPeer(t, "bob")
	p.connect(alice, bob, "alice", "bob")
	p.connect(bob, alice, "bob", "alice")
	toBob, toAlice := privateBuffer(alice, "bob"), privateBuffer(bob, "alice")

	alice.OTRRequire(toBob.wire.ID)
	bob.OTRRequire(toAlice.wire.ID)
	if _, err := bob.OTRControl(toAlice.wire.ID, "start", ""); errors.Is(err, otr.ErrUnavailable) {
		t.Skip("no OTR engine in this build")
	} else if err != nil {
		t.Fatal(err)
	}
	if _, err := alice.OTRControl(toBob.wire.ID, "start", ""); err != nil {
		t.Fatal(err)
	}

	// Until each side checks the other's fingerprint, sending stays blocked.
	// Read what the notices say and verify, as a user would after comparing.
	verify := func(c *Client, b *buffer, id relay.ID, op string) {
		t.Helper()
		for until := time.Now().Add(60 * time.Second); time.Now().Before(until); time.Sleep(100 * time.Millisecond) {
			for _, l := range lines(c, b) {
				if m := peerFingerprint.FindStringSubmatch(l); m != nil {
					arg := m[1]
					if op == "trust" {
						arg = "" // trust takes the fingerprint that was just shown
					}
					_, err := c.OTRControl(id, op, arg)
					if err != nil && strings.Contains(err.Error(), "No encrypted") {
						// Both sides started at once, so a second handshake can
						// still be settling when the first fingerprint shows up.
						break
					}
					if err != nil {
						t.Fatal(err)
					}
					return
				}
			}
		}
		t.Fatalf("no peer fingerprint appeared: %v", lines(c, b))
	}
	verify(bob, toAlice, toAlice.wire.ID, "verify")
	verify(alice, toBob, toBob.wire.ID, "trust")

	const secret = "meet at the usual place"
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		if err := alice.Input(toBob.wire.ID, secret); err == nil {
			for i, l := range lines(bob, toAlice) {
				if l == secret {
					if lock := lockOf(bob, toAlice, i); lock != otr.LockVerified {
						t.Fatalf("a message from a verified peer has lock %q", lock)
					}
					goto received
				}
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("bob never read the message; his lines: %v", lines(bob, toAlice))
received:
	// Bob answers with an action, which travels encrypted as well.
	if err := bob.Input(toAlice.wire.ID, "/me nods"); err != nil {
		t.Fatal(err)
	}
	for until := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		seen := false
		for _, l := range lines(alice, toBob) {
			seen = seen || strings.Contains(l, "nods")
		}
		if seen {
			break
		}
		if time.Now().After(until) {
			t.Fatalf("alice never saw the action: %v", lines(alice, toBob))
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.wire) == 0 {
		t.Fatal("nothing crossed the API")
	}
	for _, w := range p.wire {
		if strings.Contains(w, secret) || strings.Contains(w, "nods") || !strings.HasPrefix(w, "?OTR") {
			t.Errorf("non-ciphertext on the wire: %q", w)
		}
	}
}
