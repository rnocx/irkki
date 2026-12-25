package tui

import (
	"fmt"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
)

type targetSession struct {
	completionSession
	lines chan string
}

func (s *targetSession) Input(id relay.ID, line string) error {
	s.lines <- fmt.Sprintf("%d:%s", id, line)
	return nil
}

func TestScriptRoomCallsOnRelays(t *testing.T) {
	type buffer struct {
		id                    relay.ID
		name, server, channel string
		kind                  string
	}
	for _, c := range []struct {
		backend string
		buffers []buffer
	}{
		{"weechat", []buffer{
			{1, "core.weechat", "", "", "server"},
			{2, "irc.server.libera", "libera", "", "server"},
			{3, "irc.libera.#go", "libera", "#go", "channel"},
			{4, "irc.server.oftc", "oftc", "", "server"},
			{5, "irc.oftc.#go", "oftc", "#go", "channel"},
		}},
		{"injected-api", []buffer{
			{2, "injected.1.@status", "libera", "@status", "server"},
			{3, "injected.1.#go", "libera", "#go", "channel"},
			{4, "injected.2.@status", "oftc", "@status", "server"},
			{5, "injected.2.#go", "oftc", "#go", "channel"},
		}},
	} {
		t.Run(c.backend, func(t *testing.T) {
			a, _ := scriptFixture(t, nil)
			sent := make(chan string, 4)
			n := &network{profile: core.Profile{ID: "r", Name: "Relay", Backend: c.backend}, state: core.NewState("me"),
				status: "connected", relay: &targetSession{lines: sent}, ids: map[relay.ID]string{}, remote: map[string]relay.ID{}}
			a.networks = append(a.networks, n)
			add := func(b buffer) {
				a.relayBuffer(n, relay.Buffer{ID: b.id, Name: b.name,
					Local: map[string]string{"server": b.server, "channel": b.channel, "type": b.kind}})
			}
			for _, b := range c.buffers {
				add(b)
			}
			host := scriptHost{a}
			run := func(call func()) {
				call()
				for len(a.scriptUI) > 0 { // a refusal queues its notice behind the call
					(<-a.scriptUI)()
				}
			}
			expect := func(want string) {
				t.Helper()
				select {
				case got := <-sent:
					if got != want {
						t.Errorf("sent %q, want %q", got, want)
					}
				case <-time.After(2 * time.Second):
					t.Errorf("did not send %q", want)
				}
			}

			a.selected = selection{n, c.buffers[len(c.buffers)-1].name} // #go on oftc
			run(func() { host.Join("Relay", "#new", "key") })
			expect("5:/join #new key")
			run(func() { host.Away("Relay", "lunch") })
			expect("5:/away lunch")
			run(func() { host.Away("Relay", "") })
			expect("5:/away")
			run(func() { host.Part("Relay", "#go", "bye now") })
			expect("5:/part #go bye now")
			run(func() { host.Query("Relay", "bob") })
			expect("5:/query bob")

			// The conversation arrives after the command and is then shown.
			add(buffer{9, "private.oftc.bob", "oftc", "bob", "private"})
			if a.selected.name != "private.oftc.bob" {
				t.Errorf("query left %q on screen", a.selected.name)
			}

			// From another network there is no way to tell two servers apart.
			a.selected = selection{a.networks[0], "#go"}
			run(func() { host.Part("Relay", "#go", "") })
			run(func() { host.Join("Relay", "#new", "") })
			if len(sent) != 0 {
				t.Errorf("guessed a server: %q", <-sent)
			}

			// With one server there is nothing to guess.
			for name := range n.remote {
				if serverOf(n.metadata[name]) == "oftc" {
					delete(n.remote, name)
				}
			}
			run(func() { host.Join("Relay", "#new", "") })
			expect("2:/join #new")
			run(func() { host.Part("Relay", "#go", "") })
			expect("3:/part #go")
		})
	}
}
