package injected

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/relay"
)

type sentBodies struct {
	mu   sync.Mutex
	list []string
}

func (s *sentBodies) add(path, body string) {
	s.mu.Lock()
	s.list = append(s.list, path+" "+body)
	s.mu.Unlock()
}
func (s *sentBodies) all() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.list...)
}

// otrClient is a client for "alice" on one network with a private config dir,
// recording everything it would send to the API.
func otrClient(t *testing.T) (*Client, *sentBodies) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("APPDATA", home)
	ctx, cancel := context.WithCancel(context.Background())
	sent := &sentBodies{}
	c := &Client{
		ctx: ctx, cancel: cancel, events: make(chan relay.Event, 256), buffers: map[relay.ID]*buffer{}, keys: map[string]relay.ID{},
		servers: map[string]json.RawMessage{"net": json.RawMessage(`{"name":"Libera"}`)},
		nicks:   map[string]string{"net": "alice"}, lastseen: map[string]int64{},
	}
	c.api = &apiClient{base: "https://injected.example", token: "token", httpClient: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		sent.add(r.URL.Path, string(body))
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"ok":true}`)), Header: make(http.Header)}, nil
	})}}
	// Stop the background loops and release the identity locks before the
	// temporary directory goes, or Windows cannot delete the open lock file.
	t.Cleanup(func() {
		cancel()
		c.otrMu.Lock()
		defer c.otrMu.Unlock()
		for _, st := range c.otrs {
			st.acct.Close()
		}
	})
	return c, sent
}

func privateBuffer(c *Client, peer string) *buffer {
	c.mu.Lock()
	defer c.mu.Unlock()
	b := c.open("net", peer)
	b.wire.Local["type"] = "private"
	return b
}

func messageEvent(nick, target, text string, extra map[string]any) json.RawMessage {
	m := map[string]any{"serverId": "net", "nick": nick, "channel": target, "message": text}
	for k, v := range extra {
		m[k] = v
	}
	data, _ := json.Marshal(m)
	return data
}

func lines(c *Client, b *buffer) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []string
	for _, l := range b.wire.Lines {
		out = append(out, l.Message)
	}
	return out
}

// lockOf is the padlock state of the i-th line.
func lockOf(c *Client, b *buffer, i int) otr.Lock {
	c.mu.Lock()
	defer c.mu.Unlock()
	return otr.LockFromLineTags(b.wire.Lines[i].Tags)
}

func waitLines(t *testing.T, c *Client, b *buffer, n int) []string {
	t.Helper()
	for until := time.Now().Add(3 * time.Second); time.Now().Before(until); time.Sleep(5 * time.Millisecond) {
		if got := lines(c, b); len(got) >= n {
			return got
		}
	}
	t.Fatalf("wanted %d lines, have %v", n, lines(c, b))
	return nil
}

// Whatever the OTR engine does, text for a protected person must never be
// sent as readable chat on any path.
func TestOTRProtectedPeerNeverGetsPlaintext(t *testing.T) {
	c, sent := otrClient(t)
	b := privateBuffer(c, "bob")
	c.OTRRequire(b.wire.ID)
	_, _ = c.OTRControl(b.wire.ID, "start", "") // fails without a libotr build; the requirement is saved first

	secrets := []string{"topsecret-plain", "topsecret-action", "topsecret-msg", "topsecret-query", "topsecret-notice", "topsecret-raw"}
	inputs := []string{
		"topsecret-plain",
		"/me topsecret-action",
		"/msg bob topsecret-msg",
		"/query bob topsecret-query",
		"/notice bob topsecret-notice",
		"/raw PRIVMSG bob :topsecret-raw",
		"/raw @label=1 :alice PRIVMSG other,BOB :topsecret-raw",
		"/raw NOTICE bob :topsecret-raw",
	}
	for _, in := range inputs {
		_ = c.Input(b.wire.ID, in)
	}
	for _, line := range sent.all() {
		for _, secret := range secrets {
			if strings.Contains(line, secret) {
				t.Errorf("plaintext reached the API: %s", line)
			}
		}
	}
}

func TestOTRRefusesRawAndNoticeToProtectedPeers(t *testing.T) {
	c, sent := otrClient(t)
	b := privateBuffer(c, "bob")
	c.OTRRequire(b.wire.ID)
	for _, in := range []string{"/raw PRIVMSG bob :x", "/raw PRIVMSG #chan,bob :x", "/raw @a=b PRIVMSG BOB :x", "/raw :me NOTICE bob :x", "/notice bob x", "/ctcp bob VERSION"} {
		if err := c.Input(b.wire.ID, in); err == nil {
			t.Errorf("%q must be refused", in)
		}
	}
	if err := c.Input(b.wire.ID, "/raw PRIVMSG #chan :ok"); err != nil {
		t.Errorf("channel raw refused: %v", err)
	}
	if err := c.Input(b.wire.ID, "/raw WHOIS bob"); err != nil {
		t.Errorf("non-message raw refused: %v", err)
	}
	if got := sent.all(); len(got) != 2 {
		t.Errorf("sent %v", got)
	}
}

func TestOTRUnprotectedPeerAndChannelsStayPlain(t *testing.T) {
	c, sent := otrClient(t)
	b := privateBuffer(c, "carol")
	if err := c.Input(b.wire.ID, "hello"); err != nil {
		t.Fatal(err)
	}
	if err := c.Input(b.wire.ID, "/me waves"); err != nil {
		t.Fatal(err)
	}
	if err := c.Input(b.wire.ID, "/msg #chan hi all"); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(sent.all(), "\n")
	for _, want := range []string{`"text":"hello"`, `"type":"action"`, `"target":"#chan"`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in\n%s", want, got)
		}
	}
}

func TestOTRCiphertextEchoesAndStaleHandshakesAreNotShown(t *testing.T) {
	c, _ := otrClient(t)
	b := privateBuffer(c, "bob")
	// Our own ciphertext coming back from the server.
	c.mu.Lock()
	c.handle("irc:event:message", messageEvent("alice", "bob", "?OTR:AAMD.", map[string]any{"self": true}))
	c.handle("irc:event:message", messageEvent("alice", "bob", "?OTR:AAMD.", nil))
	c.mu.Unlock()
	if got := lines(c, b); len(got) != 0 {
		t.Fatalf("own ciphertext echo became lines: %v", got)
	}
	// A handshake from an hour ago must not be negotiated.
	old := time.Now().Add(-time.Hour).UnixMilli()
	c.mu.Lock()
	c.handle("irc:event:message", messageEvent("bob", "alice", "?OTR:AAMD.", map[string]any{"timestamp": old}))
	c.mu.Unlock()
	got := lines(c, b)
	if len(got) != 1 || got[0] != otrHistoryNote {
		t.Fatalf("stale handshake shown as %v", got)
	}
}

func TestOTRHistoryCiphertextIsReplacedNotReplayed(t *testing.T) {
	c, _ := otrClient(t)
	b := privateBuffer(c, "bob")
	c.mu.Lock()
	line, _ := c.line(b, map[string]json.RawMessage{"nick": mustJSON("bob"), "text": mustJSON("?OTR:AAMDabc")}, true)
	c.mu.Unlock()
	if line.Message != otrHistoryNote {
		t.Fatalf("history line is %q", line.Message)
	}
}

func TestOTRPlaintextFromProtectedPeerIsLabelled(t *testing.T) {
	c, _ := otrClient(t)
	b := privateBuffer(c, "bob")
	c.OTRRequire(b.wire.ID)
	c.mu.Lock()
	c.handle("irc:event:message", messageEvent("bob", "alice", "hello there", nil))
	c.mu.Unlock()
	got := waitLines(t, c, b, 1)
	if got[0] != "hello there" || lockOf(c, b, 0) != otr.LockPlain {
		t.Fatalf("got %q with lock %q", got[0], lockOf(c, b, 0))
	}
	// Once known, the label no longer needs the worker.
	c.mu.Lock()
	c.handle("irc:event:message", messageEvent("bob", "alice", "again", nil))
	c.mu.Unlock()
	if got := lines(c, b); len(got) != 2 || got[1] != "again" || lockOf(c, b, 1) != otr.LockPlain {
		t.Fatalf("got %v", got)
	}
}

func TestOTRPlaintextFromOrdinaryPeerIsUntouched(t *testing.T) {
	c, _ := otrClient(t)
	b := privateBuffer(c, "dave")
	c.mu.Lock()
	c.handle("irc:event:message", messageEvent("dave", "alice", "hi", nil))
	c.mu.Unlock()
	if got := waitLines(t, c, b, 1); got[0] != "hi" {
		t.Fatalf("got %q", got[0])
	}
}

func TestOTRControlNeedsAPrivateBuffer(t *testing.T) {
	c, _ := otrClient(t)
	c.mu.Lock()
	ch := c.open("net", "#go")
	c.mu.Unlock()
	if _, err := c.OTRControl(ch.wire.ID, "status", ""); err == nil {
		t.Error("a channel must not accept OTR")
	}
	b := privateBuffer(c, "bob")
	notices, err := c.OTRControl(b.wire.ID, "status", "")
	if err != nil || len(notices) == 0 {
		t.Errorf("status = %v, %v", notices, err)
	}
}

func TestOTRSuppressesTypingToProtectedPeers(t *testing.T) {
	c, sent := otrClient(t)
	b := privateBuffer(c, "bob")
	c.OTRRequire(b.wire.ID)
	for i := 0; i < 3; i++ {
		_ = c.Typing(b.wire.ID, "active")
	}
	for _, line := range sent.all() {
		if strings.Contains(line, "TAGMSG") {
			t.Errorf("typing leaked to a protected contact: %s", line)
		}
	}
	// A contact who isn't protected still gets typing, once the policy is known.
	other := privateBuffer(c, "carol")
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		_ = c.Typing(other.wire.ID, "active")
		for _, line := range sent.all() {
			if strings.Contains(line, "TAGMSG carol") {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("typing never reached an unprotected contact")
}

// A protected contact who renames, seen on a fresh connection, stays
// protected: the first message to the new name must not go out as plaintext.
func TestOTRRenamedProtectedContactStaysProtected(t *testing.T) {
	c, sent := otrClient(t)
	dir, err := c.otrDir("net")
	if err != nil {
		t.Fatal(err)
	}
	// A previous session protected bob.
	previous := otr.New(dir, "alice")
	_, _ = previous.Control("start", "bob", "", 120, func(string, string) error { return nil })
	previous.Close()

	st, err := c.otrFor("net", "alice")
	if err != nil {
		t.Fatal(err)
	}
	st.load() // what ConnectAPI does before any event arrives
	b := privateBuffer(c, "bob")
	c.mu.Lock()
	c.handle("irc:event:nick", mustJSON(map[string]any{"serverId": "net", "oldNick": "bob", "newNick": "bob2"}))
	c.mu.Unlock()
	_ = c.Input(b.wire.ID, "/msg bob2 secret-after-rename")
	_ = c.Input(b.wire.ID, "/query bob2 secret-after-rename")
	for _, line := range sent.all() {
		if strings.Contains(line, "secret-after-rename") {
			t.Errorf("plaintext reached the renamed contact: %s", line)
		}
	}
}

func TestOTRKeysDependOnTheAccount(t *testing.T) {
	c, _ := otrClient(t)
	one, _ := c.otrDir("net")
	c.accountName = "someone-else"
	two, _ := c.otrDir("net")
	if one == two {
		t.Error("two Injected accounts on one host must not share keys")
	}
}

func rawFrame(from, to, text string) json.RawMessage {
	return mustJSON(map[string]any{"serverId": "net", "command": "PRIVMSG", "line": ":" + from + "!" + from + "@host PRIVMSG " + to + " :" + text})
}

// OTR frames come only as raw lines, and a frame seen twice is handled once.
func TestOTRFramesArriveAsRawLinesAndDuplicatesAreIgnored(t *testing.T) {
	c, _ := otrClient(t)
	b := privateBuffer(c, "bob")
	old := time.Now().Add(-time.Hour).UnixMilli()
	frame := mustJSON(map[string]any{"serverId": "net", "command": "PRIVMSG", "timestamp": old, "line": ":bob!bob@host PRIVMSG alice :?OTR:AAMD."})
	c.mu.Lock()
	c.handle("irc:event:raw", frame)
	c.handle("irc:event:raw", frame)                                  // seen again: not processed twice
	c.handle("irc:event:raw", rawFrame("bob", "#chan", "?OTR:AAMD.")) // not for us
	c.mu.Unlock()
	if got := lines(c, b); len(got) != 1 || got[0] != otrHistoryNote {
		t.Fatalf("lines %v", got)
	}
}

func TestInjectedEncryptedChatsAreNotShownAsCiphertext(t *testing.T) {
	c, _ := otrClient(t)
	b := privateBuffer(c, "bob")
	c.mu.Lock()
	line, _ := c.line(b, map[string]json.RawMessage{"nick": mustJSON("bob"), "text": mustJSON("?IJE1abcdef")}, true)
	c.mu.Unlock()
	if line.Message != injectedEncryptedNote {
		t.Fatalf("got %q", line.Message)
	}
}

// /query with no message opens the conversation and sends nothing, so OTR has a
// buffer to attach to before anyone has said a word.
func TestEmptyQueryOpensTheConversationWithoutSending(t *testing.T) {
	c, sent := otrClient(t)
	c.mu.Lock()
	status := c.open("net", "#chan")
	c.mu.Unlock()
	if err := c.Input(status.wire.ID, "/query bob"); err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	_, opened := c.keys["net\x00"+fold("bob")]
	c.mu.Unlock()
	if !opened {
		t.Fatal("no buffer for bob")
	}
	for _, line := range sent.all() {
		// Fetching history is a GET with no body; a send carries one.
		if strings.Contains(line, "/messages ") && !strings.HasSuffix(line, "/messages ") {
			t.Fatalf("an empty /query sent something: %s", line)
		}
	}
	if err := c.Input(status.wire.ID, "/query #other"); err == nil {
		t.Fatal("a channel was opened as a private conversation")
	}
	if err := c.Input(status.wire.ID, "/msg bob"); err == nil {
		t.Fatal("/msg without text was accepted")
	}
}

// Frames are sized from the hostmask the server shows for us, so an OTR
// handshake isn't cut into dozens of 2-second API calls for a worst case that
// doesn't exist. Until it's seen, the safe size stays.
func TestFramesGrowOnceOurHostmaskIsSeen(t *testing.T) {
	c := &Client{nicks: map[string]string{"n1": "me"}}
	safe := c.budget("n1", "me", "bob")
	if safe > 160 {
		t.Fatalf("unknown hostmask should keep frames short, got %d", safe)
	}
	line := func(s string) map[string]json.RawMessage {
		return map[string]json.RawMessage{"line": mustJSON(s)}
	}
	c.learnPrefix("n1", line(":bob!b@elsewhere JOIN #go")) // someone else's prefix
	c.learnPrefix("n1", line(":me!~me@host.example PRIVMSG bob :hi"))
	if got := c.budget("n1", "me", "bob"); got != 350 {
		t.Fatalf("known hostmask should reach the 350-byte relay limit, got %d", got)
	}
	if c.budget("n2", "me", "bob") > 160 {
		t.Fatal("one network's hostmask leaked into another")
	}
}

// The server's USERHOST answer is enough to learn our hostmask, including for
// an operator whose nick comes back starred.
func TestHostmaskIsLearnedFromAUserhostReply(t *testing.T) {
	for _, reply := range []string{":srv 302 me :me=+~me@host.example", ":srv 302 me :me*=-~me@host.example"} {
		c := &Client{nicks: map[string]string{"n1": "me"}}
		c.learnPrefix("n1", map[string]json.RawMessage{"line": mustJSON(reply)})
		if got := c.ownPrefix["n1"]; got != "me!~me@host.example" {
			t.Errorf("%q learned %q", reply, got)
		}
	}
	c := &Client{nicks: map[string]string{"n1": "me"}}
	c.learnPrefix("n1", map[string]json.RawMessage{"line": mustJSON(":srv 302 me :bob=+b@elsewhere")})
	c.learnPrefix("n1", map[string]json.RawMessage{"line": mustJSON(":srv 302 me :")})
	if c.ownPrefix["n1"] != "" {
		t.Fatalf("someone else's hostmask was taken as ours: %q", c.ownPrefix["n1"])
	}
}

func TestOpenPlainQuery(t *testing.T) {
	c, sent := otrClient(t)
	c.mu.Lock()
	ch := c.open("net", "#go")
	c.mu.Unlock()
	if err := c.OpenPlainQuery(ch.wire.ID, "bob"); err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	id := c.keys["net\x00bob"]
	c.mu.Unlock()
	if id == 0 || len(sent.all()) != 0 {
		t.Fatal("expected a local buffer without a history request or message")
	}
	c.OTRRequire(id)
	if err := c.OpenPlainQuery(ch.wire.ID, "bob"); err == nil {
		t.Fatal("protected query opened")
	}
}
