package session

import (
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/injected"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
)

func TestInjectedScopedDetails(t *testing.T) {
	m, n, _ := relayNetwork(t)
	m.Lock()
	defer m.Unlock()
	n.Profile.Backend = "injected-api"
	for i, id := range []string{"one", "two"} {
		b := relay.Buffer{ID: relay.ID(i + 1), Name: id, Local: map[string]string{"server_id": id, "server": id, "type": "server", "plugin": "irc"}}
		n.relayResponse(relay.Response{Type: "buffer", BufferID: b.ID, Body: body(t, b)})
	}
	g, h := n.relayS.bindings[1].net, n.relayS.bindings[2].net
	if g == h {
		t.Fatal("networks merged")
	}
	n.relayResponse(relay.Response{Type: "injected-whois", BufferID: 1, Body: body(t, injected.Whois{Nick: "bob", Info: irc.UserInfo{RealName: "Example Bob", Channels: "#go", IdleKnown: true}})})
	if info, ok := g.State.Roster.Info("Bob"); !ok || info.RealName != "Example Bob" || !info.IdleKnown {
		t.Fatal(info)
	}
	if _, ok := h.State.Roster.Info("bob"); ok {
		t.Fatal("WHOIS escaped network")
	}
	g.Masks = core.NewMaskList("#go", 0)
	feed := func(id relay.ID) {
		n.relayResponse(relay.Response{Type: "line", BufferID: id, Event: "buffer_line_added", Body: body(t, relay.Line{Message: "367 #go *!*@host setter 1700000000", Tags: []string{"irc_367"}})})
	}
	feed(2)
	if len(g.Masks.Rows) != 0 {
		t.Fatal("wrong network")
	}
	feed(1)
	if len(g.Masks.Rows) != 1 {
		t.Fatal(g.Masks)
	}
	g.State.Buffer("#go")
	g.JoinFocus = "#go"
	var flash string
	m.OnCommandError = func(network *Network, message string) {
		if network == g {
			flash = message
		}
	}
	n.relayResponse(relay.Response{Type: "injected-error", BufferID: 1, Body: body(t, injected.CommandError{Target: "#GO", Message: "denied"})})
	if flash != "denied" || g.JoinFocus != "" || !strings.Contains(entries(g, "#go"), "denied") || g.Masks.Error != "denied" {
		t.Fatal(flash, g.JoinFocus, g.Masks)
	}
}
