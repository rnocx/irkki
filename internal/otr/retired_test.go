package otr

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// usedSignal is an account as an older build left it: each contact in marks
// carries that protocol, and those in required are protected.
func usedSignal(t *testing.T, required, marks string) *Account {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "account")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"required.json": required, "protocols.json": marks} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	a := New(dir, "me")
	t.Cleanup(a.Close)
	return a
}

func discard(string, string) error { return nil }

// sends reports whether a chat line to peer would leave as plaintext.
func sends(t *testing.T, a *Account, peer string) bool {
	t.Helper()
	sent := false
	handled, err := a.Send(peer, "hello", 400, discard, func() error { sent = true; return nil })
	if handled == sent || handled && err == nil {
		t.Fatal("neither sent nor refused", handled, sent, err)
	}
	return sent
}

func TestSignalContactStaysBlocked(t *testing.T) {
	for _, mark := range []string{"signal", "something newer"} {
		a := usedSignal(t, `{"bob":true}`, `{"bob":"`+mark+`"}`)
		if sends(t, a, "Bob") {
			t.Fatal(mark, "sent in plaintext")
		}
		if _, err := a.Control("start", "bob", "signal", 400, discard); !errors.Is(err, ErrSignalRetired) {
			t.Fatal(mark, "start signal", err)
		}
		for _, op := range []string{"verify", "trust"} {
			if _, err := a.Control(op, "bob", "", 400, discard); !errors.Is(err, ErrSignalRetired) {
				t.Fatal(mark, op, err)
			}
		}
		if got, err := a.Control("status", "bob", "", 400, discard); err != nil || !strings.Contains(strings.Join(got, " "), "/otr off") {
			t.Fatal(mark, got, err)
		}
		if sends(t, a, "bob") {
			t.Fatal(mark, "one of those unblocked it")
		}
	}
}

func TestSignalContactCanBeReleased(t *testing.T) {
	for _, op := range []string{"off", "stop"} {
		a := usedSignal(t, `{"bob":true}`, `{"bob":"signal"}`)
		if _, err := a.Control(op, "bob", "", 400, discard); err != nil {
			t.Fatal(op, err)
		}
		if !sends(t, a, "bob") {
			t.Fatal(op, "still blocked")
		}
	}
}

// Without an OTR engine start fails, and must leave the contact protected.
func TestSignalContactMovesToOTR(t *testing.T) {
	a := usedSignal(t, `{"bob":true}`, `{"bob":"signal"}`)
	_, _ = a.Control("start", "bob", "", 400, discard)
	if proto, err := a.protoOf("bob"); err != nil || proto != ProtoOTR {
		t.Fatal("mark kept", proto, err)
	}
	if sends(t, a, "bob") {
		t.Fatal("sent in plaintext")
	}
}

func TestSignalContactIsNotSwitchedByThem(t *testing.T) {
	a := usedSignal(t, `{"bob":true}`, `{"bob":"signal"}`)
	for i, want := range []int{1, 0} {
		plain, notices, err := a.Receive("bob", "?OTRv3?", 400, discard)
		if plain != "" || err != nil || len(notices) != want {
			t.Fatal(i, plain, notices, err)
		}
	}
	if proto, _ := a.protoOf("bob"); proto != ProtoSignal || a.engine != nil {
		t.Fatal("switched", proto)
	}
}

func TestSignalFrameStartsNothing(t *testing.T) {
	a := usedSignal(t, `{}`, `{}`)
	for i, want := range []int{1, 0} {
		plain, notices, err := a.Receive("eve", "?SIG1|a|1|1|b", 400, discard)
		if plain != "" || err != nil || len(notices) != want {
			t.Fatal(i, plain, notices, err)
		}
	}
	if !sends(t, a, "eve") {
		t.Fatal("a stranger protected themselves")
	}
}

// /otr off left the mark behind in older builds.
func TestSignalMarkWithoutProtectionIsIgnored(t *testing.T) {
	a := usedSignal(t, `{}`, `{"bob":"signal"}`)
	if !sends(t, a, "bob") {
		t.Fatal("blocked again")
	}
	if got, err := a.Control("status", "bob", "", 400, discard); err != nil || !strings.HasPrefix(got[0], "OTR disabled") {
		t.Fatal(got, err)
	}
}

func TestSignalMarkFollowsARename(t *testing.T) {
	a := usedSignal(t, `{"bob":true}`, `{"bob":"signal"}`)
	if err := a.Rename("bob", "rob"); err != nil {
		t.Fatal(err)
	}
	if sends(t, a, "rob") {
		t.Fatal("sent in plaintext")
	}
	if proto, _ := a.protoOf("rob"); proto != ProtoSignal {
		t.Fatal("mark lost", proto)
	}
}

func TestDamagedSignalMarksBlock(t *testing.T) {
	a := usedSignal(t, `{"bob":true}`, `{`)
	if sends(t, a, "bob") {
		t.Fatal("sent in plaintext")
	}
}

// The new nick has to be protected on disk even when the marks can't be read.
func TestRenameWithDamagedMarksStillProtects(t *testing.T) {
	a := usedSignal(t, `{"bob":true}`, `{`)
	if err := a.Rename("bob", "rob"); err == nil {
		t.Fatal("damage went unreported")
	}
	later := New(a.dir, "me")
	a.Close()
	t.Cleanup(later.Close)
	if sends(t, later, "rob") {
		t.Fatal("sent in plaintext")
	}
}

func TestRenameDoesNotReviveALeftoverMark(t *testing.T) {
	a := usedSignal(t, `{"bob":true}`, `{"rob":"signal"}`)
	if err := a.Rename("bob", "rob"); err != nil {
		t.Fatal(err)
	}
	if old, err := a.retired("rob", map[string]bool{"rob": true}); err != nil || old {
		t.Fatal("rob is taken for a Signal contact", old, err)
	}
	if sends(t, a, "rob") {
		t.Fatal("sent in plaintext")
	}
}

// Renaming an OTR contact onto a protected Signal one leaves that one as it was.
func TestRenameOntoASignalContactKeepsItsMark(t *testing.T) {
	a := usedSignal(t, `{"bob":true,"rob":true}`, `{"rob":"signal"}`)
	if err := a.Rename("bob", "rob"); err != nil {
		t.Fatal(err)
	}
	if proto, _ := a.protoOf("rob"); proto != ProtoSignal {
		t.Fatal("mark lost", proto)
	}
}
