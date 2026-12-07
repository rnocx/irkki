package tui

import (
	"testing"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
)

func TestOwnNickUsesBackendNickForBuffersWithoutMetadata(t *testing.T) {
	meta := func(nick string) relay.Buffer { return relay.Buffer{Local: map[string]string{"nick": nick}} }
	n := &network{state: core.NewState("irkki_guest"), metadata: map[string]relay.Buffer{"#a": meta("alice"), "#b": meta("alice")}}
	if got := n.ownNick("Server"); got != "alice" {
		t.Fatalf("status window nick = %q, want the backend nick", got)
	}
	if got := n.ownNick("#a"); got != "alice" {
		t.Fatalf("buffer nick = %q", got)
	}
	n.metadata["#c"] = meta("bob")
	if got := n.ownNick("Server"); got != "irkki_guest" {
		t.Fatalf("with several different nicks the profile nick should win, got %q", got)
	}
	if got := (&network{state: core.NewState("me")}).ownNick("#x"); got != "me" {
		t.Fatalf("plain IRC nick = %q", got)
	}
}
