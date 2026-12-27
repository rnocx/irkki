package session

import (
	"testing"

	"github.com/rnocx/irkki/internal/relay"
)

func TestServerArtRelayEntry(t *testing.T) {
	m, n, _ := relayNetwork(t)
	m.Lock()
	defer m.Unlock()
	n.Profile.Backend = "injected-api"
	for _, live := range []bool{false, true} {
		raw := "  \x0304,01  ██   "
		e := n.relayEntry(relay.Buffer{ID: 1}, relay.Line{Prefix: "--", Message: raw, Tags: []string{"irc_372"}}, live)
		if !e.MOTD || e.Text != raw {
			t.Fatal(e)
		}
	}
}
