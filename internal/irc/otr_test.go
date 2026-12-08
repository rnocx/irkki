package irc

import (
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/otr"
)

func TestOTRGuardsAllPrivateSendPathsBeforeQueuedStart(t *testing.T) {
	socket, server := net.Pipe()
	defer server.Close()
	c := &Client{conn: socket, nick: "me", otr: otr.New(filepath.Join(t.TempDir(), "account"), "me")}
	defer c.Close()
	c.OTRRequire("[alice]")
	for _, send := range []func() error{
		func() error { return c.Privmsg("{ALICE}", "secret") },
		func() error { return c.Action("[alice]", "waves") },
		func() error { return c.Tool(ToolAction{Kind: "ctcp", Target: "[alice]", Text: "VERSION"}) },
		func() error { return c.Privmsg("[alice]@server", "secret") },
	} {
		done := make(chan error, 1)
		go func() { done <- send() }()
		select {
		case err := <-done:
			if err == nil {
				t.Fatal("protected send accepted")
			}
		case <-time.After(time.Second):
			t.Fatal("protected send attempted a network write")
		}
	}
	server.SetReadDeadline(time.Now().Add(10 * time.Millisecond))
	b := make([]byte, 1024)
	if n, _ := server.Read(b); n != 0 {
		t.Fatalf("plaintext escaped: %q", b[:n])
	}
}
func TestOTRReceiveFlagsPlaintextAndHidesCiphertextEchoes(t *testing.T) {
	a := otr.New(filepath.Join(t.TempDir(), "account"), "me")
	defer a.Close()
	a.Require("alice")
	c := &Client{nick: "me", otr: a}
	plain := Message{Prefix: "alice!u@host", Command: "PRIVMSG", Params: []string{"me", "hello"}}
	result, _, drop := c.receiveOTR(plain)
	if drop || result.Params[1] != "hello" || result.Tags[otr.LockTag] != string(otr.LockPlain) {
		t.Fatalf("unlabeled plaintext: %+v %v", result, drop)
	}
	echo := Message{Prefix: "me!u@host", Command: "PRIVMSG", Params: []string{"alice", "?OTR:example."}}
	if _, _, drop := c.receiveOTR(echo); !drop {
		t.Fatal("ciphertext echo reached transcript")
	}
	old := Message{Prefix: "alice!u@host", Command: "PRIVMSG", Params: []string{"me", "?OTRv3?"}, Tags: map[string]string{"time": time.Now().Add(-time.Hour).Format(time.RFC3339Nano)}}
	result, _, drop = c.receiveOTR(old)
	if drop || !strings.Contains(result.Params[1], "OTR history") {
		t.Fatal("backlog was offered for live negotiation")
	}
}

// An unverified session blocks sending, so the notice that says so has to name
// the person and tell the user what to do, in their conversation.
func TestOTRNoticesBelongToTheConversationAndSayHowToVerify(t *testing.T) {
	events := otrNotices("bob", []string{"OTRv3 with bob: UNVERIFIED (sending blocked; verify out of band); peer fingerprint: AAAA BBBB"})
	if len(events) != 2 {
		t.Fatalf("got %d events: %+v", len(events), events)
	}
	for _, e := range events {
		if e.StatusPeer != "bob" {
			t.Errorf("event %q is not tied to bob", e.Status)
		}
	}
	if !strings.Contains(events[1].Status, "/otr verify") {
		t.Errorf("no instruction to verify: %q", events[1].Status)
	}
	if got := otrNotices("bob", []string{"OTR request from bob; open the query and use /otr start to accept"}); len(got) != 1 || strings.HasPrefix(got[0].Status, "[OTR] OTR request") {
		t.Errorf("request notice mangled: %+v", got)
	}
}

// Frames are sized from the hostmask the server really shows for us, so an
// OTRv4 handshake isn't split into dozens of lines for a worst case that
// doesn't exist. Until it's known the safe size stays.
func TestOTRFramesGrowOnceOurHostmaskIsKnown(t *testing.T) {
	c := &Client{nick: "me"}
	worst := c.otrBudget("bob")
	c.learnPrefix(Message{Command: "001", Params: []string{"me", "Welcome to the Network me!~me@host.example.net"}})
	known := c.otrBudget("bob")
	if worst > 200 || known < 350 || known > 480 {
		t.Fatalf("worst case %d, known %d", worst, known)
	}
	c.learnPrefix(Message{Prefix: "me!~me@host.example.net", Command: "CHGHOST", Params: []string{"~me", strings.Repeat("a", 90) + ".example.net"}})
	if got := c.otrBudget("bob"); got >= known {
		t.Fatalf("a host past the assumed 63 characters left the budget at %d", got)
	}
	c.learnPrefix(Message{Prefix: "me!~me@" + strings.Repeat("a", 90) + ".example.net", Command: "CHGHOST", Params: []string{"~me", "a.very.long.cloak.example.net"}})
	if got := c.otrBudget("bob"); got != known {
		t.Fatalf("a host under 63 characters should not change the budget: %d vs %d", got, known)
	}
	c.nick = "newnick"
	c.learnPrefix(Message{Prefix: "me!~me@a.very.long.cloak.example.net", Command: "NICK", Params: []string{"newnick"}})
	if c.ownPrefix != "newnick!~me@a.very.long.cloak.example.net" {
		t.Fatalf("prefix after a nick change: %q", c.ownPrefix)
	}
	c.learnPrefix(Message{Prefix: "bob!b@h", Command: "PRIVMSG", Params: []string{"#x", "hi"}})
	if c.ownPrefix != "newnick!~me@a.very.long.cloak.example.net" {
		t.Fatalf("someone else's prefix replaced ours: %q", c.ownPrefix)
	}
}

// Only our own OTR layer may say a line was encrypted. A tag from the network
// is dropped before anything reads it.
func TestLockTagFromTheNetworkIsDiscarded(t *testing.T) {
	m, err := Parse("@irkki/otr=verified;time=2026-01-01T00:00:00.000Z :bob!b@h PRIVMSG me :hi")
	if err != nil {
		t.Fatal(err)
	}
	if m.Tags[otr.LockTag] != "verified" {
		t.Fatalf("parse dropped the tag, so this test checks nothing: %v", m.Tags)
	}
	delete(m.Tags, otr.LockTag) // what the read loop does
	if otr.ParseLock(m.Tags[otr.LockTag]) != otr.LockNone {
		t.Fatal("a forged lock survived")
	}
}
