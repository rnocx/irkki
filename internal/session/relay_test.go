package session

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"errors"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/relay"
	"slices"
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
func (s *stubRelay) sent() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Join(s.inputs, "|")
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

// nativeStub is a WeeChat session of a given age.
type nativeStub struct {
	*stubRelay
	have    bool
	version string
}

func (s nativeStub) NativeOTR() (bool, string) { return s.have, s.version }

// On WeeChat Irkki runs no OTR of its own, so a window must not offer it, and
// a typed /otr belongs to WeeChat's plugin when it can have one.
func TestWeeChatOTRIsLeftToWeeChat(t *testing.T) {
	for _, have := range []bool{true, false} {
		m, n, stub := relayNetwork(t)
		session := nativeStub{stub, have, "4.10.0"}
		m.Lock()
		n.relayS.session = session
		n.Client = n.newRelayClient(true)
		local := map[string]string{"channel": "bob", "type": "private"}
		n.relayResponse(relay.Response{Type: "buffers", Body: body(t, []relay.Buffer{{ID: 7, Name: "irc.libera.bob", ShortName: "bob", Local: local}})})
		if n.OTR() != nil {
			t.Fatal("a WeeChat buffer offers Irkki's own OTR")
		}
		handled, err := n.WeeChatOTR("bob", "/otr start", func(err error) { t.Error(err) })
		m.Unlock()
		if !handled {
			t.Fatal("/otr was not taken for WeeChat")
		}
		if !have {
			if err == nil || !strings.Contains(err.Error(), "4.10.0") || stub.sent() != "" {
				t.Fatalf("old WeeChat: err=%v sent=%q", err, stub.sent())
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		waitFor(t, m, "/otr reaching WeeChat", func() bool { return stub.sent() == "7:/otr start" })
	}
}

// A conversation opened in the window is opened on the relay too, or there is
// nothing there to send to or encrypt.
func TestOpeningAQueryOpensItOnTheRelay(t *testing.T) {
	m, n, stub := relayNetwork(t)
	m.Lock()
	n.relayResponse(relay.Response{Type: "buffers", Body: body(t, []relay.Buffer{{ID: 1, Name: "core.weechat", Local: map[string]string{}}})})
	n.Open("#go")
	n.Open("bob")
	m.Unlock()
	waitFor(t, m, "/query reaching the relay", func() bool { return stub.sent() == "1:/query bob" })
}

// encryptingStub is a session that encrypts for itself, as Injected does.
type encryptingStub struct {
	*stubRelay
	required []relay.ID
	control  []string
}

func (s *encryptingStub) OTRRequire(id relay.ID) { s.required = append(s.required, id) }
func (s *encryptingStub) OTRControl(id relay.ID, op, arg string) ([]string, error) {
	s.control = append(s.control, id.String()+":"+op+":"+arg)
	return nil, nil
}
func (s *encryptingStub) OTRSession(id relay.ID) (otr.Lock, bool) {
	return otr.LockVerified, id == 7
}

// A window knows people by nickname; the session that encrypts knows buffers.
func TestInjectedOTRIsKeyedByNickname(t *testing.T) {
	m, n, stub := relayNetwork(t)
	session := &encryptingStub{stubRelay: stub}
	m.Lock()
	defer m.Unlock()
	n.relayS.session = session
	n.Client = n.newRelayClient(true)
	local := map[string]string{"channel": "bob", "type": "private"}
	n.relayResponse(relay.Response{Type: "buffers", Body: body(t, []relay.Buffer{{ID: 7, Name: "injected.1.bob", ShortName: "bob", Local: local}})})
	controls := n.OTR()
	if controls == nil {
		t.Fatal("no OTR on a session that encrypts")
	}
	controls.OTRRequire("Bob")
	if _, err := controls.OTRControl("bob", "start", "signal"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(session.required, []relay.ID{7}) || !slices.Equal(session.control, []string{"7:start:signal"}) {
		t.Fatalf("required=%v control=%v", session.required, session.control)
	}
	state := controls.(interface{ OTRSession(string) (otr.Lock, bool) })
	if lock, known := state.OTRSession("BOB"); !known || lock != otr.LockVerified {
		t.Fatalf("session = %q %v", lock, known)
	}
	if _, err := controls.OTRControl("carol", "trust", ""); !errors.Is(err, relay.ErrNoOTRBuffer) {
		t.Fatalf("an unknown person: %v", err)
	}
}

func TestForwardCommandOnRelayBackends(t *testing.T) {
	m, n, stub := relayNetwork(t)
	m.Lock()
	defer m.Unlock()
	n.Client.(*relayClient).bind("#go", relay.Buffer{ID: 2})
	report := func(err error) { t.Error(err) }
	if handled, err := n.ForwardCommand("#go", "/window 2", report); !handled || err != nil {
		t.Fatalf("handled=%v err=%v", handled, err)
	}
	if handled, err := n.ForwardCommand("#go", "/a\nb", report); !handled || err == nil {
		t.Errorf("a multi-line command went out: handled=%v err=%v", handled, err)
	}
	m.Unlock()
	for i := 0; i < 2000 && stub.sent() == ""; i++ {
		time.Sleep(time.Millisecond)
	}
	m.Lock()
	if got := stub.sent(); got != "2:/window 2" {
		t.Errorf("relay input %q", got)
	}
	// Injected has a fixed set of commands.
	n.Profile.Backend = "injected-api"
	n.relayS.owner.Profile.Backend = "injected-api"
	if handled, err := n.ForwardCommand("#go", "/window 2", report); !handled || err == nil {
		t.Errorf("injected: handled=%v err=%v", handled, err)
	}
	direct := m.Add(core.Profile{ID: "d", Nick: "me"})
	if handled, _ := direct.ForwardCommand("#go", "/window 2", report); handled {
		t.Error("a direct connection has no backend to forward to")
	}
}

// A query the user closed is parked when the backend lists it. Opening it again
// has to bind it, or OTR cannot find the person's buffer.
func TestReopeningAClosedQueryBindsItForOTR(t *testing.T) {
	m, n, stub := relayNetwork(t)
	session := &encryptingStub{stubRelay: stub}
	m.Lock()
	defer m.Unlock()
	n.relayS.session = session
	n.Client = n.newRelayClient(true)
	n.Closed = n.Closed.Close(n.State.Roster, "bob")
	local := map[string]string{"channel": "bob", "type": "private"}
	n.relayResponse(relay.Response{Type: "buffers", Body: body(t, []relay.Buffer{{ID: 7, Name: "injected.1.bob", ShortName: "bob", Local: local}})})
	if _, err := n.OTR().OTRControl("bob", "status", ""); !errors.Is(err, relay.ErrNoOTRBuffer) {
		t.Fatalf("a parked buffer should not be bound yet: %v", err)
	}
	n.Open("bob")
	if _, err := n.OTR().OTRControl("bob", "stop", ""); err != nil {
		t.Fatalf("after reopening: %v", err)
	}
	if !slices.Equal(session.control, []string{"7:stop:"}) {
		t.Fatalf("control = %v", session.control)
	}
}

func TestWeeChatOTRControlsAndPadlock(t *testing.T) {
	m, n, stub := relayNetwork(t)
	m.Lock()
	defer m.Unlock()
	n.relayS.session = nativeStub{stub, true, "5.0.0-dev"}
	n.Client = n.newRelayClient(true)
	if n.OTR() != nil {
		t.Fatal("scripts must not get an OTR controller on WeeChat")
	}
	local := map[string]string{"type": "private", "channel": "bob", "server": "libera", "plugin": "irc"}
	n.relayResponse(relay.Response{Type: "buffers", Body: body(t, []relay.Buffer{{ID: 5, Name: "irc.libera.bob", ShortName: "bob", Local: local}})})
	// The buffer lives in the per-server network the window shows.
	var group *Network
	for _, g := range n.relayS.groups {
		group = g
	}
	if group == nil {
		t.Fatal("no per-server network")
	}
	view := group.OTRView()
	if view == nil {
		t.Fatal("no controls on a WeeChat that has the plugin")
	}
	state := view.(interface{ OTRSession(string) (otr.Lock, bool) })
	if _, known := state.OTRSession("bob"); known {
		t.Fatal("a session nobody reported on should be unknown")
	}
	say := func(msg string) {
		line := body(t, relay.Line{ID: 1, Prefix: "=otr=", Message: msg, Displayed: true})
		n.relayResponse(relay.Response{Type: "line", Event: "buffer_line_added", BufferID: 5, Body: line})
	}
	for _, c := range []struct {
		msg  string
		want otr.Lock
	}{
		{"Unauthenticated OTR session started.", otr.LockUnverified},
		{"Authenticated OTR session started.", otr.LockVerified},
		{"OTR session ended.", otr.LockNone},
	} {
		say(c.msg)
		if got, known := state.OTRSession("Bob"); !known || got != c.want {
			t.Fatalf("after %q: %q %v, want %q", c.msg, got, known, c.want)
		}
	}
	for op, want := range map[string]string{"start": "/otr start", "stop": "/otr finish", "status": "/otr status", "trust": "/otr trust"} {
		if _, err := view.OTRControl("bob", op, ""); err != nil {
			t.Fatalf("%s: %v", op, err)
		}
		if !strings.Contains(stub.sent(), "5:"+want) {
			t.Errorf("%s sent %q", op, stub.sent())
		}
	}
	if _, err := view.OTRControl("bob", "verify", "abcd"); err == nil {
		t.Error("a typed fingerprint cannot be checked by WeeChat's plugin")
	}
	if _, err := view.OTRControl("carol", "start", ""); !errors.Is(err, relay.ErrNoOTRBuffer) {
		t.Errorf("unknown person: %v", err)
	}
}

func TestWeeChatOTRLocalVariablesBackTheLockWhenNoLineSaidAnything(t *testing.T) {
	if lockFromLocals(map[string]string{"otr_encrypted": "true", "otr_authenticated": "true"}) != otr.LockVerified ||
		lockFromLocals(map[string]string{"otr_encrypted": "true", "otr_authenticated": "false"}) != otr.LockUnverified ||
		lockFromLocals(map[string]string{"otr_encrypted": "false"}) != otr.LockNone {
		t.Fatal("buffer variables map to the wrong lock")
	}
}

func TestRelayToolAndTopicInput(t *testing.T) {
	m, n, stub := relayNetwork(t)
	m.Lock()
	client := n.Client.(*relayClient)
	client.bind("#go", relay.Buffer{ID: 2})
	m.Unlock()
	if err := client.Tool(irc.ToolAction{Kind: "kick", Channel: "#go", Target: "bob"}); err != nil {
		t.Fatal(err)
	}
	if err := client.SetTopic("#go", ""); err != nil {
		t.Fatal(err)
	}
	if got := stub.sent(); got != "2:/kick #go bob|2:/topic -delete" {
		t.Errorf("relay input %q", got)
	}
}

// A lock belongs to one buffer. A new buffer under an old nickname must not
// inherit it, and a renamed buffer must not lose it.
func TestWeeChatOTRLockFollowsTheBuffer(t *testing.T) {
	m, n, _ := relayNetwork(t)
	m.Lock()
	defer m.Unlock()
	private := func(id relay.ID, nick string) relay.Buffer {
		return relay.Buffer{ID: id, Name: "irc.libera." + nick, ShortName: nick, LastRead: -1,
			Local: map[string]string{"type": "private", "channel": nick, "otr_encrypted": "false"}}
	}
	show := func(b relay.Buffer) {
		n.relayResponse(relay.Response{Type: "buffer", Body: body(t, b)})
	}
	verify := func(id relay.ID) {
		n.relayResponse(relay.Response{Type: "line", BufferID: id, Body: body(t, relay.Line{ID: 1, Date: "2024-05-01T10:00:00Z",
			Prefix: "=otr=", Message: "Authenticated OTR session started", Displayed: true})})
	}
	lock := func(nick string) otr.Lock {
		l, _ := weechatOTR{n.Client.(*relayClient)}.OTRSession(nick)
		return l
	}

	show(private(2, "bob"))
	verify(2)
	show(private(2, "bobby"))
	if got := lock("bobby"); got != otr.LockVerified {
		t.Errorf("renamed buffer: lock %v, want verified", got)
	}
	show(private(3, "bob"))
	if got := lock("bob"); got != otr.LockNone {
		t.Errorf("new buffer after a rename: lock %v, want none", got)
	}

	verify(3)
	n.relayClosed(3)
	show(private(4, "bob"))
	if got := lock("bob"); got != otr.LockNone {
		t.Errorf("new buffer after a close: lock %v, want none", got)
	}
}

func TestWeeChatBufferLifecycle(t *testing.T) {
	m, n, _ := relayNetwork(t)
	m.Lock()
	defer m.Unlock()
	b := relay.Buffer{ID: 7, Name: "test", LastRead: -1}
	n.relayBuffer(b, false)
	buf := n.State.Buffer("test")
	line := relay.Line{ID: 0, Displayed: true, Message: "before", Prefix: "alice", Date: "2026-01-02T03:04:05Z"}
	send := func(event string) {
		n.relayResponse(relay.Response{Event: event, Type: "line", BufferID: 7, Body: body(t, line)})
	}
	send("buffer_line_added")
	buf.SetCounts(0, 0)
	line.Message = "after"
	send("buffer_line_data_changed")
	if len(buf.Lines) != 1 || !strings.Contains(buf.Lines[0], "after") || buf.Unread != 0 {
		t.Fatal(buf)
	}
	line.Displayed = false
	b.Lines = []relay.Line{line}
	n.relayResponse(relay.Response{RequestID: "filters:7", Type: "buffer", Body: body(t, b)})
	if len(buf.Entries) != 0 {
		t.Fatal("filtered line still visible")
	}
	line.Displayed = true
	b.Lines = []relay.Line{line}
	n.relayResponse(relay.Response{RequestID: "filters:7", Type: "buffer", Body: body(t, b)})
	if len(buf.Lines) != 1 || buf.Unread != 0 {
		t.Fatal("unhidden line should be silent")
	}
	send("buffer_line_removed")
	if len(buf.Lines) != 0 {
		t.Fatal("removed line still visible")
	}
	send("buffer_line_added")
	if len(buf.Lines) != 1 {
		t.Fatal("line ID could not be reused")
	}
	n.Typing.Set("test", "alice", "active", time.Now())
	n.relayResponse(relay.Response{Event: "typing_buffer_reset", BufferID: 7})
	if n.Typing.Any("test", time.Now()) {
		t.Fatal("typing not reset")
	}
	n.relayResponse(relay.Response{Event: "buffer_closed", BufferID: 7})
	if n.relayS.bindings[7] != nil {
		t.Fatal("closed buffer still bound")
	}
}

func TestWeeChatCloseKeepsChannel(t *testing.T) {
	m, n, stub := relayNetwork(t)
	m.Lock()
	n.relayBuffer(relay.Buffer{ID: 7, Name: "#go"}, false)
	n.CloseBuffer("#go")
	if !n.Closed.Has(n.State.Roster, "#go") || n.WeeChatBufferID("#go") != 7 {
		t.Error("local close lost binding")
	}
	n.Reopen("#go")
	m.Unlock()
	if stub.sent() != "" {
		t.Fatal(stub.sent())
	}
}

func TestWeeChatMergedTargetsAndUpgrade(t *testing.T) {
	m, n, stub := relayNetwork(t)
	m.Lock()
	defer m.Unlock()
	n.Profile.WeeChat.FollowHidden = true
	var buffers []relay.Buffer
	for i, name := range []string{"#a", "#b", "#c"} {
		b := relay.Buffer{ID: relay.ID(i + 1), Name: "irc.net." + name, Number: 3, Hidden: i == 2, LastRead: -1, Local: map[string]string{"plugin": "irc", "server": "net", "channel": name, "type": "channel"}, Lines: []relay.Line{{ID: 1, Date: "2026-01-01T10:00:00Z", Message: name, Displayed: true}}}
		buffers = append(buffers, b)
		n.relayBuffer(b, false)
	}
	child := m.Network("r1/relay/irc:net")
	base := child.State.Buffer("#b")
	view := child.WeeChatTranscript(base)
	if len(view.Entries) != 2 || len(base.Entries) != 1 || !strings.Contains(view.Entries[0].Text, "irc.net.#a") {
		t.Fatal(view)
	}
	if err := child.Client.(*relayClient).input("#b", "hello"); err != nil || stub.sent() != "2:hello" {
		t.Fatal(err, stub.sent())
	}
	child.Profile.WeeChat.SeparateBuffers = true
	if child.WeeChatTranscript(base) != base {
		t.Fatal("separate preference ignored")
	}
	n.relayResponse(relay.Response{Type: "buffers", RequestID: "snapshot", Body: body(t, buffers[:1])})
	if child.WeeChatBufferID("#b") != 0 || child.WeeChatBufferID("#a") != 1 {
		t.Fatal("stale binding after upgrade")
	}
}

func TestWeeChatUnreadSelectionFetchesMissingLines(t *testing.T) {
	for _, leave := range []bool{false, true} {
		m, n, stub := relayNetwork(t)
		m.Lock()
		cached := make([]relay.Line, 40)
		for i := range cached {
			cached[i] = relayLine(i, i, "cached")
		}
		b := mentionChannel(n, -1, cached...)
		child := m.Network("r1/relay/irc:libera")
		m.Focused = true
		hotlist(t, n, 1, 1)
		if !b.NeedsRelayLines() {
			m.Unlock()
			t.Fatal("missing hotlist gap")
		}
		stub.fetch = relay.Response{Type: "lines", BufferID: 2, Body: body(t, []relay.Line{cached[39], relayLine(40, 40, "missing"), relayLine(41, 41, "me: ping", "notify_highlight")})}
		m.SetViewing(child, "#go")
		done := make(chan struct{})
		if !child.RefreshWeeChatUnread("#go", func() { close(done) }) {
			m.Unlock()
			t.Fatal("skipped refresh")
		}
		child.MarkRead("#go")
		if b.Unread != 2 {
			m.Unlock()
			t.Fatal("cleared before fetching")
		}
		if leave {
			m.SetViewing(n, "Server")
		}
		m.Unlock()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("did not finish refresh")
		}
		m.Lock()
		if len(b.Entries) != 42 || !strings.Contains(b.Entries[40].Text, "missing") || b.NeedsRelayLines() {
			t.Errorf("entries %d, counts %d/%d", len(b.Entries), b.Unread, b.Highlights)
		}
		if leave && (b.Unread != 2 || b.Highlights != 1) || !leave && b.Unread != 0 {
			t.Errorf("leave=%v unread=%d highlights=%d", leave, b.Unread, b.Highlights)
		}
		m.Unlock()
	}
}

func TestWeeChatRenamePreservesSelection(t *testing.T) {
	m, n, _ := relayNetwork(t)
	m.Lock()
	defer m.Unlock()
	n.relayBuffer(relay.Buffer{ID: 7, Name: "old", LastRead: -1}, false)
	b := n.State.Buffer("old")
	m.SetViewing(n, "old")
	n.relayBuffer(relay.Buffer{ID: 7, Name: "new", LastRead: -1}, false)
	if _, target := m.Viewing(); target != "new" || b != n.State.Buffer("new") || n.WeeChatBufferID("old") != 0 || n.WeeChatBufferID("new") != 7 {
		t.Fatal(target)
	}
}

func TestIRCartRelayEntry(t *testing.T) {
	m, n, _ := relayNetwork(t)
	m.Lock()
	defer m.Unlock()
	raw := "  \x1b[91;40m▀▄\x1b[48;2;8;9;10m  \x1b[0m  "
	line := relay.Line{ID: 2, Prefix: "artist", Message: raw, Displayed: true, Tags: []string{"nick_artist", "irc_privmsg"}}
	for _, live := range []bool{false, true} {
		entry := n.relayEntry(relay.Buffer{ID: 1}, line, live)
		if entry.Text != "<artist> "+raw {
			t.Errorf("live=%t: relay altered art: %q", live, entry.Text)
		}
	}
}

func TestWeeChatNotifyChange(t *testing.T) {
	m, n, _ := relayNetwork(t)
	m.Lock()
	defer m.Unlock()
	b := relay.Buffer{ID: 7, Name: "irc.test.#go", Notify: "none", Local: map[string]string{"server": "test", "type": "channel", "plugin": "irc", "channel": "#go"}}
	n.relayResponse(relay.Response{Type: "buffers", Body: body(t, []relay.Buffer{b})})
	child := n.relayGroup(b)
	if got := child.WeeChatMetadata("#go").Notify; got != "none" {
		t.Fatalf("initial level %q", got)
	}
	for _, level := range []string{"highlight", "message", "all"} {
		b.Notify = level
		n.relayResponse(relay.Response{Type: "buffer", Event: "buffer_notify_changed", BufferID: b.ID, Body: body(t, b)})
		if got := child.WeeChatMetadata("#go").Notify; got != level {
			t.Fatalf("updated level %q, want %q", got, level)
		}
	}
}
