package tui

import (
	"testing"

	"github.com/rnocx/irkki/internal/relay"
)

// On Injected the terminal's buffer is named irc.libera.alice. /otr must still
// get a nickname it can use and find the buffer again to show its notices.
func TestOTRCommandOnARelayBufferUsesTheNickname(t *testing.T) {
	a, n := scriptFixture(t, nil)
	n.profile.Backend = "injected-api"
	n.metadata = map[string]relay.Buffer{"irc.libera.alice": {ShortName: "alice", Local: map[string]string{"server": "libera", "channel": "alice"}}}
	n.state.Buffer("irc.libera.alice")
	a.selected = selection{n, "irc.libera.alice"}
	a.refreshScriptContext()
	c := a.scriptCtx.Load()
	found := false
	for _, b := range c.Networks[0].Buffers {
		found = found || b == "alice"
	}
	if !found {
		t.Fatalf("scripts don't see the nickname: %v", c.Networks[0].Buffers)
	}
	if sel, ok := a.scriptTarget(n.profile.Name, "alice"); !ok || sel.name != "irc.libera.alice" {
		t.Fatalf("notices for alice would not find the buffer: %v %v", sel, ok)
	}
}
