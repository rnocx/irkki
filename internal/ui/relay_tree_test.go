package ui

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/rnocx/irkki/internal/relay"
)

func relayTree(t *testing.T) (*workspace, *view) {
	s, v, _, _ := scriptFixture(t, nil)
	v.profile = connectionProfile{ID: "wc", Name: "WeeChat", Backend: "weechat"}
	v.channels = []string{"Server"}
	v.history = map[string][]chatLine{}
	v.relayState = &relayState{bindings: map[relay.ID]relayBinding{}, groups: map[string]*view{}, refresh: map[relay.ID]bool{}}
	v.relayBuffer(relay.Buffer{ID: 1, Name: "core.weechat", Local: map[string]string{}}, false)
	v.relayBuffer(relay.Buffer{ID: 2, Name: "irc.libera.#go", Local: map[string]string{"type": "channel", "channel": "#go", "nick": "me", "server": "libera", "plugin": "irc"}}, false)
	v.relayBuffer(relay.Buffer{ID: 3, Name: "irc.libera.#rust", Local: map[string]string{"type": "channel", "channel": "#rust", "nick": "me", "server": "libera", "plugin": "irc"}}, false)
	v.relayBuffer(relay.Buffer{ID: 4, Name: "irc.oftc.#debian", Local: map[string]string{"type": "channel", "channel": "#debian", "nick": "me", "server": "oftc", "plugin": "irc"}}, false)
	return s, v
}

func describe(s *workspace) []string {
	var out []string
	for _, e := range s.entries() {
		out = append(out, fmt.Sprintf("%d|%s|%s|%t", e.depth, e.view.profile.Name, e.buffer, e.root))
	}
	return out
}

func TestRelayNetworksAreDrawnUnderTheirConnection(t *testing.T) {
	s, _ := relayTree(t)
	got := describe(s)
	want := []string{
		"0|WeeChat|Server|true",
		"1|WeeChat / libera|Server|true",
		"2|WeeChat / libera|#go|false",
		"2|WeeChat / libera|#rust|false",
		"1|WeeChat / oftc|Server|true",
		"2|WeeChat / oftc|#debian|false",
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("rows:\n got %q\nwant %q", got, want)
	}
}

func TestCollapsingARelayNetworkOrConnection(t *testing.T) {
	s, v := relayTree(t)
	libera := v.relayState.groups["irc:libera"]
	s.toggleGroup(libera)
	if got := describe(s); len(got) != 4 || got[1] != "1|WeeChat / libera|Server|true" || got[2] != "1|WeeChat / oftc|Server|true" {
		t.Errorf("collapsed network: %q", got)
	}
	s.toggleGroup(v)
	if got := describe(s); len(got) != 1 {
		t.Errorf("collapsed connection should hide everything under it: %q", got)
	}
}

func TestRelayNetworkRowShowsItsOwnName(t *testing.T) {
	s, v := relayTree(t)
	libera := v.relayState.groups["irc:libera"]
	if parent := s.relayParent(libera); parent != v {
		t.Fatalf("parent = %v", parent)
	}
	item := newSidebarItem()
	item.set(sidebarEntry{view: libera, buffer: "Server", root: true, depth: 1})
	if item.label.Text != "libera" {
		t.Errorf("label = %q", item.label.Text)
	}
	item.set(sidebarEntry{view: v, buffer: "Server", root: true})
	if item.label.Text != "WeeChat" {
		t.Errorf("label = %q", item.label.Text)
	}
}

func TestRelayNetworkLayoutIsNotStoredUnderTheConnection(t *testing.T) {
	_, v := relayTree(t)
	libera := v.relayState.groups["irc:libera"]
	if id, network := libera.sharedKey(); id != "wc" || network != "relay:irc:libera" {
		t.Errorf("network key = %q %q", id, network)
	}
	if id, network := v.sharedKey(); id != "wc" || network != "" {
		t.Errorf("connection key = %q %q", id, network)
	}
}

func TestSnapshotDropsBuffersAWindowDoesNotOwn(t *testing.T) {
	s, v := relayTree(t)
	// An older version saved the networks' channels under the connection.
	v.channels = []string{"Server", "#go", "#rust", "#gone"}
	v.hidden["#gone"] = true
	libera := v.relayState.groups["irc:libera"]
	libera.channels = append(libera.channels, "#debian")
	v.pruneRelayBuffers()
	if fmt.Sprint(v.channels) != "[Server]" {
		t.Errorf("connection buffers = %v", v.channels)
	}
	if fmt.Sprint(libera.channels) != "[Server #go #rust]" {
		t.Errorf("network buffers = %v", libera.channels)
	}
	if got := describe(s); len(got) != 6 || got[1] != "1|WeeChat / libera|Server|true" {
		t.Errorf("rows = %q", got)
	}
}

func TestRelayWindowsOnlyListBuffersBoundToThem(t *testing.T) {
	_, v := relayTree(t)
	libera := v.relayState.groups["irc:libera"]
	// Saved layout names buffers that aren't bound here.
	v.channels = append(v.channels, "#stale")
	libera.channels = append(libera.channels, "#debian", "#gone")
	if got := fmt.Sprint(v.visibleBuffers()); got != "[Server]" {
		t.Errorf("connection lists %v", got)
	}
	if got := fmt.Sprint(libera.visibleBuffers()); got != "[Server #go #rust]" {
		t.Errorf("network lists %v", got)
	}
	// Nothing is bound yet, so only the status row shows.
	v.relayState = nil
	if got := fmt.Sprint(v.visibleBuffers()); got != "[Server]" {
		t.Errorf("offline connection lists %v", got)
	}
}

func TestInjectedAPIWindowsFollowTheSameRule(t *testing.T) {
	_, v := relayTree(t)
	v.profile.Backend = "injected-api"
	v.channels = append(v.channels, "#stale")
	if got := fmt.Sprint(v.visibleBuffers()); got != "[Server]" {
		t.Errorf("injected-api connection lists %v", got)
	}
}

func TestFlatNetworkListPutsNetworksBesideTheConnection(t *testing.T) {
	s, v := relayTree(t)
	s.setFlatNetworks(true)
	want := []string{
		"0|WeeChat|Server|true",
		"0|WeeChat / libera|Server|true",
		"1|WeeChat / libera|#go|false",
		"1|WeeChat / libera|#rust|false",
		"0|WeeChat / oftc|Server|true",
		"1|WeeChat / oftc|#debian|false",
	}
	if got := describe(s); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("flat rows:\n got %q\nwant %q", got, want)
	}
	// Networks and the connection each collapse separately.
	s.toggleGroup(v.relayState.groups["irc:libera"])
	if got := describe(s); len(got) != 4 || got[1] != "0|WeeChat / libera|Server|true" || got[2] != "0|WeeChat / oftc|Server|true" {
		t.Errorf("collapsing one network: %q", got)
	}
	s.toggleGroup(v)
	if got := describe(s); len(got) != 4 || got[0] != "0|WeeChat|Server|true" || got[3] != "1|WeeChat / oftc|#debian|false" {
		t.Errorf("collapsing the connection should leave its networks: %q", got)
	}
	s.setFlatNetworks(false)
	if got := describe(s); len(got) != 1 {
		t.Errorf("nested again, a collapsed connection hides its networks: %q", got)
	}
}

func TestClosedRelayBufferStaysClosedAcrossAReconnect(t *testing.T) {
	_, v := relayTree(t)
	libera := v.relayState.groups["irc:libera"]
	bob := relay.Buffer{ID: 9, Name: "irc.libera.bob", Local: map[string]string{"type": "private", "channel": "bob", "nick": "me", "server": "libera", "plugin": "irc"}}
	v.relayBuffer(bob, false)
	if fmt.Sprint(libera.visibleBuffers()) != "[Server #go #rust bob]" {
		t.Fatalf("before closing: %v", libera.visibleBuffers())
	}
	// User closes it, then the relay reports the close.
	body, _ := json.Marshal(bob)
	v.relayResponse(relay.Response{Type: "buffer", BufferID: 9, Event: "buffer_closed", Body: body})
	if !libera.closedBuffers.Has(libera.roster, "bob") {
		t.Fatal("the close was not remembered")
	}
	// Reconnect, and the new session lists bob again.
	v.relayState.bindings = map[relay.ID]relayBinding{}
	v.relayState.groups = map[string]*view{"irc:libera": libera}
	for id, name := range map[relay.ID]string{2: "#go", 3: "#rust"} {
		v.relayBuffer(relay.Buffer{ID: id, Name: "irc.libera." + name, Local: map[string]string{"type": "channel", "channel": name, "nick": "me", "server": "libera", "plugin": "irc"}}, false)
	}
	v.relayBuffer(bob, false)
	if got := libera.visibleBuffers(); len(got) != 3 || got[0] != "Server" {
		t.Errorf("closed conversation came back: %v", libera.visibleBuffers())
	}
	if _, bound := v.relayState.bindings[9]; bound {
		t.Error("a closed buffer was bound")
	}
	// Reopening by hand brings it back.
	libera.reopenClosedBuffer("bob")
	if got := libera.visibleBuffers(); len(got) != 4 || got[3] != "bob" {
		t.Errorf("after reopening: %v", libera.visibleBuffers())
	}
	if len(v.relayState.parked) != 0 {
		t.Errorf("still parked: %v", v.relayState.parked)
	}
}
