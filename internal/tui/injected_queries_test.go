package tui

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
)

func TestServerArtTerminal(t *testing.T) {
	raw := "  /\\  "
	m, err := irc.Parse(":irc.example 372 me :- " + raw + "\r\n")
	if err != nil {
		t.Fatal(err)
	}
	s := core.NewState("me")
	s.Apply(m)
	e := relayEntry(relay.Line{Prefix: "--", Message: raw, Tags: []string{"irc_372"}}, true, "me")
	for _, row := range []core.Entry{e, s.Buffer("Server").Entries[0]} {
		if !row.MOTD || splitEntry(row).Body != raw {
			t.Fatal(row)
		}
	}
}

func TestInjectedTerminalHistoricalQueries(t *testing.T) {
	a, n := workflowFixture(t)
	n.profile.Backend = "injected-api"
	n.ids = map[relay.ID]string{}
	n.remote = map[string]relay.ID{}
	n.groups = map[string]relay.Group{}
	n.profile.NetworkSettings = map[string]core.BufferSettings{"relay:id:one": {Closed: map[string]bool{"bob": true}}}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for i, server := range []string{"one", "two", "three"} {
		b := relay.Buffer{ID: relay.ID(i + 1), Name: server + ".bob", Local: map[string]string{"server_id": server, "server": server, "type": "private", "channel": "Bob"}}
		a.relayBuffer(n, b)
		b.Lines = []relay.Line{{ID: 1, Date: now, Message: "old", Displayed: true, Tags: []string{"nick_Bob"}}}
		a.relayBuffer(n, b)
		if a.selectionExists(selection{n, b.Name}) {
			t.Fatalf("history opened %s", server)
		}
	}
	a.relayEvent(n, relay.Response{Type: "hotlist", Body: json.RawMessage(`[{"buffer_id":1,"count":[0,0,0,1]},{"buffer_id":2,"count":[0,0,0,1]}]`)})
	if a.selectionExists(selection{n, "one.bob"}) || !a.selectionExists(selection{n, "two.bob"}) {
		t.Fatal("did not respect network-scoped closure and unread activity")
	}
	a.cancel() // No UI event loop in this fixture.
	sent := make(chan string, 1)
	n.relay = inputRelay{dialogRelay: dialogRelay{Session: &completionSession{}}, sent: sent}
	a.relayBuffer(n, relay.Buffer{ID: 4, Name: "three.server", Local: map[string]string{"server_id": "three", "server": "three", "type": "server"}})
	a.sendRelayInput(n, "three.server", "/query bob", false)
	select {
	case cmd := <-sent:
		if cmd != "/query bob" {
			t.Fatal(cmd)
		}
	case <-time.After(time.Second):
		t.Fatal("query not sent")
	}
	if a.selected.name != "three.bob" || len(n.state.Buffer("three.bob").Entries) != 1 {
		t.Fatal("manual query lost history")
	}
	data, _ := json.Marshal(relay.Line{ID: 2, Date: now, Message: "new", Displayed: true, Tags: []string{"nick_Bob"}})
	a.relayEvent(n, relay.Response{Type: "line", BufferID: 1, Event: "buffer_line_added", Body: data})
	if !a.selectionExists(selection{n, "one.bob"}) || n.closed.Has(n.state.Roster, "one.bob") || len(n.state.Buffer("one.bob").Entries) != 2 || a.selected.name != "three.bob" {
		t.Fatal("live message did not restore the correct conversation")
	}
}
