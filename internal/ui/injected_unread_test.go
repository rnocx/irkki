package ui

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/relay"
)

// Injected line IDs are hashes, and it never reports a last-read line ID. A
// buffer snapshot must therefore not turn already-read lines unread again.
func TestInjectedSnapshotsDoNotResurrectReadLines(t *testing.T) {
	v := featureView(t)
	v.profile.Backend = "injected-api"
	v.relayState = &relayState{bindings: map[relay.ID]relayBinding{}, groups: map[string]*view{}}
	base := time.Now().Add(-time.Hour)
	mk := func(i int, text string) relay.Line {
		return relay.Line{ID: relay.ID(900000 + i*7919), Date: base.Add(time.Duration(i) * time.Minute).Format(time.RFC3339Nano), Prefix: "bob", Message: text, Displayed: true, Tags: []string{"nick_bob"}}
	}
	lines := []relay.Line{mk(1, "one"), mk(2, "two"), mk(3, "three")}
	buf := func(ls []relay.Line) relay.Buffer {
		return relay.Buffer{ID: 3, Name: "injected.net.#dev", Local: map[string]string{"channel": "#dev", "nick": "alex", "type": "channel"}, Lines: ls}
	}
	v.selectBuffer("#design")
	v.relayBuffer(buf(lines), false)
	first := v.counts.Unread("#dev")
	v.selectBuffer("#dev") // user reads it
	v.selectBuffer("#design")
	if got := v.counts.Unread("#dev"); got != 0 {
		t.Fatal("read channel still unread", got, "(initial", first, ")")
	}
	// A new live message arrives while the channel is not watched.
	live := mk(4, "four")
	body, _ := json.Marshal(live)
	v.relayResponse(relay.Response{Type: "line", BufferID: 3, Body: body, Event: "buffer_line_added"})
	if got := v.counts.Unread("#dev"); got != 1 {
		t.Fatal("new message should be 1 unread, got", got)
	}
	// Injected re-sends the whole buffer on nicklist/topic events.
	v.relayBuffer(buf(append(lines, live)), false)
	if got := v.counts.Unread("#dev"); got != 1 {
		t.Fatal("snapshot changed the unread count to", got)
	}
}

func TestServerGroupViewsCanSendReadMarkers(t *testing.T) {
	s, parent, _ := unifiedFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	parent.connectionContext = ctx
	parent.profile.Backend = "injected-api"
	parent.relayState = &relayState{bindings: map[relay.ID]relayBinding{}, groups: map[string]*view{}, refresh: map[relay.ID]bool{}}
	_ = s
	group := parent.relayGroup(relay.Buffer{ID: 7, Name: "injected.net.#dev", Local: map[string]string{"plugin": "irc", "server": "Libera", "channel": "#dev", "nick": "alex"}})
	if group == nil || group == parent {
		t.Fatal("expected a per-server group view")
	}
	if group.connectionContext == nil {
		t.Fatal("server group view cannot send read markers: no connection context")
	}
}
