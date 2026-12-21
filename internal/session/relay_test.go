package session

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
)

func mustParse(t *testing.T, line string) irc.Message {
	t.Helper()
	m, err := irc.Parse(line)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// stubRelay records what the frontend sends and serves canned fetches.
type stubRelay struct {
	mu     sync.Mutex
	inputs []string
	reads  []relay.ID
	fetch  relay.Response
}

func (s *stubRelay) Close() error           { return nil }
func (s *stubRelay) Run(chan<- relay.Event) {}
func (s *stubRelay) Input(id relay.ID, text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.inputs = append(s.inputs, id.String()+":"+text)
	return nil
}
func (s *stubRelay) Read(id relay.ID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reads = append(s.reads, id)
	return nil
}
func (s *stubRelay) Fetch(relay.ID, int) (relay.Response, error) { return s.fetch, nil }
func (s *stubRelay) Request(string, any) (relay.Response, error) { return relay.Response{}, nil }

func relayNetwork(t *testing.T) (*Manager, *Network, *stubRelay) {
	t.Helper()
	m := NewManager()
	m.Lock()
	n := m.Add(core.Profile{ID: "r1", Name: "Relay", Backend: "weechat", Address: "wss://example.invalid", Nick: "me"})
	stub := &stubRelay{}
	n.Relay = stub
	n.relayS = &relayState{session: stub, owner: n, bindings: map[relay.ID]*binding{}, groups: map[string]*Network{}, refresh: map[relay.ID]bool{}}
	n.Client = n.newRelayClient(true)
	n.Ready = true
	m.Unlock()
	return m, n, stub
}

func body(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestRelayBuffersGroupIntoServerNetworks(t *testing.T) {
	m, n, stub := relayNetwork(t)
	m.Lock()
	defer m.Unlock()
	local := map[string]string{"plugin": "irc", "server": "libera", "nick": "me", "channel": "#go", "type": "channel"}
	buffers := []relay.Buffer{
		{ID: 1, Name: "core.weechat", Local: map[string]string{"type": "server"}, LastRead: -1},
		{ID: 2, Name: "irc.libera.#go", ShortName: "#go", Title: "Go talk", Local: local, LastRead: 1, Lines: []relay.Line{
			{ID: 1, Date: "2024-05-01T10:00:00Z", Prefix: "bob", Message: "old", Displayed: true, Tags: []string{"irc_privmsg", "nick_bob"}},
			{ID: 2, Date: "2024-05-01T10:01:00Z", Prefix: "bob", Message: "me: hi", Displayed: true, Tags: []string{"irc_privmsg", "nick_bob", "notify_highlight"}},
		}, Root: relay.Group{Nicks: []relay.Nick{{Name: "bob", Prefix: "@", Visible: true}, {Name: "me", Visible: true}}}},
	}
	n.relayResponse(relay.Response{Type: "buffers", Body: body(t, buffers)})

	child := m.Network("r1/relay/irc:libera")
	if child == nil || child.Parent != n || !child.Ready {
		t.Fatalf("no per-server network: %+v", child)
	}
	b := child.State.Buffer("#go")
	if b.Topic != "Go talk" || len(b.Entries) != 2 {
		t.Fatalf("buffer: topic=%q entries=%d", b.Topic, len(b.Entries))
	}
	if b.Unread != 1 || b.Highlights != 1 {
		t.Errorf("unread %d highlights %d, want only the line after last_read", b.Unread, b.Highlights)
	}
	if got := child.State.Roster.Members("#go"); len(got) != 2 {
		t.Errorf("nicklist: %v", got)
	}
	if !strings.Contains(entries(child, "#go"), "<bob> me: hi") {
		t.Errorf("entries: %q", entries(child, "#go"))
	}

	// A live line, then our own message goes through the relay input.
	line := relay.Line{ID: 3, Date: time.Now().Format(time.RFC3339Nano), Prefix: "bob", Message: "live", Displayed: true, Tags: []string{"irc_privmsg", "nick_bob"}}
	n.relayResponse(relay.Response{Type: "line", BufferID: 2, Event: "buffer_line_added", Body: body(t, line)})
	if b.Unread != 2 {
		t.Errorf("live line unread = %d", b.Unread)
	}
	echo, err := child.Client.SendChat("#go", "hello", false)
	if err != nil || !echo || len(stub.inputs) != 1 || stub.inputs[0] != "2:hello" {
		t.Errorf("send: echo=%v err=%v inputs=%v", echo, err, stub.inputs)
	}

	// Hotlist counts replace the local ones for buffers not on screen.
	n.relayResponse(relay.Response{Type: "hotlist", Body: body(t, []map[string]any{{"buffer_id": 2, "count": []int{0, 0, 0, 4}}})})
	if b.Highlights < 1 {
		t.Errorf("hotlist ignored: %d/%d", b.Unread, b.Highlights)
	}

	// Typing comes from the relay for the bound buffer.
	n.relayResponse(relay.Response{Type: "typing", BufferID: 2, Body: body(t, relay.Typing{Nick: "bob", State: "active"})})
	if child.TypingLine("#go", time.Now()) == "" {
		t.Error("relay typing not shown")
	}

	// Reading in the viewed buffer writes the position back through the relay.
	m.SetViewing(child, "#go")
	child.MarkRead("#go")
	waitReads := func() bool { stub.mu.Lock(); defer stub.mu.Unlock(); return len(stub.reads) > 0 }
	m.Unlock()
	for i := 0; i < 2000 && func() bool { m.Lock(); defer m.Unlock(); return !waitReads() }(); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	m.Lock()
	if !waitReads() {
		t.Error("read position not sent to the relay")
	}

	// Closing the buffer on the relay removes it here.
	n.relayResponse(relay.Response{Type: "buffer", Event: "buffer_closed", BufferID: 2, Body: body(t, relay.Buffer{ID: 2})})
	for _, name := range child.Buffers() {
		if name == "#go" {
			t.Error("closed relay buffer still listed")
		}
	}
}

func TestRelayOlderLinesMerge(t *testing.T) {
	m, n, stub := relayNetwork(t)
	m.Lock()
	defer m.Unlock()
	b := relay.Buffer{ID: 5, Name: "irc.x.#a", Local: map[string]string{"channel": "#a"}, LastRead: -1, Lines: []relay.Line{
		{ID: 10, Date: "2024-05-01T10:10:00Z", Prefix: "bob", Message: "newer", Displayed: true, Tags: []string{"nick_bob"}},
	}}
	n.relayResponse(relay.Response{Type: "buffers", Body: body(t, []relay.Buffer{b})})
	older := b
	older.Lines = []relay.Line{
		{ID: 9, Date: "2024-05-01T10:09:00Z", Prefix: "bob", Message: "older", Displayed: true, Tags: []string{"nick_bob"}},
		{ID: 10, Date: "2024-05-01T10:10:00Z", Prefix: "bob", Message: "newer", Displayed: true, Tags: []string{"nick_bob"}},
	}
	stub.fetch = relay.Response{Type: "buffer", Body: body(t, older)}
	n.TakeShift("#a")
	n.relayResponse(relay.Response{Type: "buffer", RequestID: "older:100", BufferID: 5, Body: body(t, older)})
	if got := entries(n, "#a"); got != "<bob> older|<bob> newer" {
		t.Errorf("merge: %q", got)
	}
	if n.TakeShift("#a") != 1 {
		t.Error("older lines did not report a scroll shift")
	}
}

// The reader goroutine finds a relay buffer's network and name without the
// manager lock, which is what a script filter needs to rewrite a live line.
func TestRelayBufferLookupForFilters(t *testing.T) {
	m, n, _ := relayNetwork(t)
	m.Lock()
	local := map[string]string{"plugin": "irc", "server": "libera", "nick": "me", "channel": "#go", "type": "channel"}
	n.relayResponse(relay.Response{Type: "buffers", Body: body(t, []relay.Buffer{
		{ID: 2, Name: "irc.libera.#go", ShortName: "#go", Local: local, LastRead: -1},
	})})
	child := m.Network("r1/relay/irc:libera")
	m.Unlock()
	netID, name, ok := n.relayS.lookup(2)
	if !ok || netID != child.ID || name != "#go" {
		t.Fatalf("lookup = %q %q %v", netID, name, ok)
	}
	h := &fakeHooks{}
	line := relay.Line{Message: "buy spam", Displayed: true}
	if _, drop := h.FilterRelay(n.relayS.lookup, relay.Response{Event: "buffer_line_added", BufferID: 2, Body: body(t, line)}); !drop {
		t.Error("the filter should see the buffer and drop the line")
	}
	m.Lock()
	n.relayClosed(2)
	m.Unlock()
	if _, _, ok := n.relayS.lookup(2); ok {
		t.Error("closed buffer still resolves")
	}
}
