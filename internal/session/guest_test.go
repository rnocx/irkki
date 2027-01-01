//go:build !noweb

package session

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relayapi"
	"github.com/rnocx/irkki/internal/webbridge"
)

const guestPassword = "fixture password"

// guestHost stands in for the Irkki that runs the relay.
type guestHost struct {
	*webbridge.Feed
	reads chan webbridge.Action
	sent  chan webbridge.Send
}

func (h guestHost) Act(_ context.Context, a webbridge.Action) error {
	h.reads <- a
	return nil
}

func hostLine(cursor uint64, text string) webbridge.Line {
	return webbridge.Line{Cursor: cursor, At: time.Unix(1_700_000_000+int64(cursor), 0), Text: text}
}

func startGuestHost(t *testing.T, networks []webbridge.Network) (guestHost, *relayapi.Server) {
	t.Helper()
	h := guestHost{webbridge.NewFeed(), make(chan webbridge.Action, 16), make(chan webbridge.Send, 16)}
	t.Cleanup(h.Close)
	h.Publish(networks)
	s, err := relayapi.Start(relayapi.Config{Address: "127.0.0.1:0", SyncReads: true, Queries: true, Access: relayapi.Access{Commands: true},
		Verify: func(p string) bool { return p == guestPassword }}, h)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Stop)
	return h, s
}

func guestProfile(url string) core.Profile {
	return core.Profile{ID: "remote:home", Backend: "irkki", Name: "home", Address: url, DisableTLS: true, Reconnect: true}
}

func waitState(t *testing.T, m *Manager, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		m.Lock()
		ok := done()
		m.Unlock()
		if ok {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func connectGuest(t *testing.T, m *Manager, url, password string) *Network {
	t.Helper()
	m.Lock()
	n := m.Add(guestProfile(url))
	n.connect(n.Profile, password, "")
	m.Unlock()
	t.Cleanup(m.Shutdown)
	return n
}

func bufferText(n *Network, name string) []string {
	var out []string
	for _, e := range n.State.Buffer(name).Entries {
		if e.RelayCursor != 0 {
			out = append(out, e.Text)
		}
	}
	return out
}

func TestGuestReadsTheHost(t *testing.T) {
	_, s := startGuestHost(t, []webbridge.Network{
		{ID: 1, Name: "alpha", Buffers: []webbridge.Buffer{
			{ID: 2, Target: 4, Name: "#go", OwnNick: "me", Topic: "gophers", Members: []webbridge.Member{{Nick: "ann", Prefix: "@"}, {Nick: "me"}}, Lines: []webbridge.Line{hostLine(1, "<ann> one")}},
			{ID: 3, Target: 5, Name: "Server", Private: true, Lines: []webbridge.Line{hostLine(2, "<Server> private")}},
			{ID: 6, Name: "status", Status: true, Lines: []webbridge.Line{hostLine(3, "welcome\x1b[2J\nto alpha")}},
		}},
		{ID: 7, Name: "beta", Buffers: []webbridge.Buffer{{ID: 8, Target: 9, Name: "#go", Lines: []webbridge.Line{hostLine(4, "<bob> two")}}}},
	})
	m := NewManager()
	owner := connectGuest(t, m, s.URL, guestPassword)
	waitState(t, m, "the networks", func() bool { return len(m.Children(owner)) == 2 })
	m.Lock()
	defer m.Unlock()
	children := m.Children(owner)
	alpha, beta := children[0], children[1]
	if alpha.Label() != "home / alpha" || beta.Label() != "home / beta" || !alpha.IsRelay() || !alpha.Listed() {
		t.Fatal(alpha.Label(), beta.Label())
	}
	if !slices.Equal(bufferText(alpha, "#go"), []string{"<ann> one"}) || !slices.Equal(bufferText(beta, "#go"), []string{"<bob> two"}) {
		t.Fatal("channels of the same name mixed", bufferText(alpha, "#go"), bufferText(beta, "#go"))
	}
	if alpha.State.Buffer("#go").Topic != "gophers" || alpha.State.Nick != "me" || alpha.State.Roster.Prefix("#go", "ann") != "@" {
		t.Fatal("channel details", alpha.State.Buffer("#go").Topic, alpha.State.Nick)
	}
	// A private chat may not stand in for the server buffer.
	if !slices.Equal(bufferText(alpha, "Server (2)"), []string{"<Server> private"}) {
		t.Fatal("private chat", alpha.Buffers(), bufferText(alpha, "Server (2)"), alpha.State.Buffer("Server (2)").Entries)
	}
	server := bufferText(alpha, "Server")
	if len(server) != 1 || strings.ContainsAny(server[0], "\x1b\n") {
		t.Fatalf("server buffer %q", server)
	}
	if owner.Status != "Connected · home" || m.Network("remote:home") != owner {
		t.Fatal(owner.Status)
	}
}

func TestGuestWrongPasswordDoesNotRetry(t *testing.T) {
	_, s := startGuestHost(t, []webbridge.Network{{ID: 1, Name: "alpha"}})
	m := NewManager()
	owner := connectGuest(t, m, s.URL, "not the password")
	waitState(t, m, "the refusal", func() bool { return strings.HasPrefix(owner.Status, "Authentication failed") })
}

func TestGuestHistoryAndReads(t *testing.T) {
	lines := []webbridge.Line{}
	for i := range 150 {
		lines = append(lines, hostLine(uint64(i+1), "<ann> "+strings.Repeat("x", 1+i%3)))
	}
	h, s := startGuestHost(t, []webbridge.Network{{ID: 1, Name: "alpha", Buffers: []webbridge.Buffer{
		{ID: 2, Target: 4, Name: "#go", HasOlder: true, ReadTarget: 77, Lines: lines},
	}}})
	m := NewManager()
	owner := connectGuest(t, m, s.URL, guestPassword)
	var alpha *Network
	waitState(t, m, "the channel", func() bool {
		if c := m.Children(owner); len(c) == 1 {
			alpha = c[0]
		}
		return alpha != nil && len(alpha.State.Buffer("#go").Entries) > 0
	})
	m.Lock()
	held := len(alpha.State.Buffer("#go").Entries)
	if held >= 150 || !alpha.CanLoadOlder("#go") {
		t.Fatal("window of", held)
	}
	// Scrolled up, nothing is reported as read.
	m.ViewingHeld = true
	m.SetViewing(alpha, "#go")
	alpha.MarkRead("#go")
	m.Unlock()
	select {
	case a := <-h.reads:
		t.Fatal("read while scrolled up", a)
	case <-time.After(200 * time.Millisecond):
	}
	m.Lock()
	m.ViewingHeld = false
	alpha.MarkRead("#go")
	alpha.MarkRead("#go")
	alpha.RequestHistory("#go", true)
	m.Unlock()
	select {
	case a := <-h.reads:
		if a.Kind != "read" || a.Target != 77 {
			t.Fatal(a)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("not reported as read")
	}
	waitState(t, m, "older lines", func() bool { return len(alpha.State.Buffer("#go").Entries) == 150 })
	m.Lock()
	defer m.Unlock()
	if alpha.TakeShift("#go") != 150-held || alpha.CanLoadOlder("#go") {
		t.Fatal("history state")
	}
	select {
	case a := <-h.reads:
		t.Fatal("same position reported twice", a)
	default:
	}
}

// The states below are given to the guest directly.

func applyState(n *Network, epoch string, buffers ...relayapi.Buffer) {
	n.guest.apply(relayapi.Delivery{State: relayapi.State{Epoch: epoch, Buffers: buffers}})
}

func offlineGuest(t *testing.T) (*Manager, *Network) {
	t.Helper()
	m := NewManager()
	m.Lock()
	n := m.Add(guestProfile("http://127.0.0.1:1"))
	n.guest = &guest{owner: n, chats: map[uint64]*guestChat{}}
	n.Ready = true
	t.Cleanup(func() { m.Unlock() })
	return m, n
}

func row(id uint64, name string, lines ...relayapi.Line) relayapi.Buffer {
	return relayapi.Buffer{Network: 1, Group: 1, ID: id, Target: id + 100, Server: "alpha", Name: name, Nick: "me", Lines: lines}
}

func said(cursor uint64, text string) relayapi.Line {
	return relayapi.Line{Cursor: cursor, At: time.Now().Add(time.Duration(cursor) * time.Millisecond), Text: text, Unread: true, Highlight: true}
}

func TestGuestFollowsChanges(t *testing.T) {
	m, owner := offlineGuest(t)
	var alerts []string
	var closed []string
	m.OnAlert = func(_ *Network, buffer string, e core.Entry) { alerts = append(alerts, buffer+":"+e.Text) }
	m.OnRelayClosing = func(_ *Network, buffer string) { closed = append(closed, buffer) }

	applyState(owner, "A", row(2, "#go", said(1, "one")), row(3, "#old", said(2, "two")))
	alpha := m.Children(owner)[0]
	if len(alerts) != 0 {
		t.Fatal("alerted for the first window", alerts)
	}
	alpha.Notice("#go", "a local note")
	// A rebind keeps the transcript, and a part removes the channel.
	rebound := row(2, "#go", said(1, "one"), said(4, "four"))
	rebound.Target = 500
	applyState(owner, "A", rebound)
	if !slices.Equal(bufferText(alpha, "#go"), []string{"one", "four"}) || alpha.chatFor("#go").binding != 500 {
		t.Fatal("rebind", bufferText(alpha, "#go"))
	}
	if !slices.ContainsFunc(alpha.State.Buffer("#go").Entries, func(e core.Entry) bool { return e.Text == "a local note" }) {
		t.Fatal("local note lost")
	}
	if !slices.Equal(alerts, []string{"#go:four"}) || !slices.Equal(closed, []string{"#old"}) || slices.Contains(alpha.Buffers(), "#old") {
		t.Fatal(alerts, closed, alpha.Buffers())
	}
	alpha.SetFlag("#go", core.FlagMute, true)
	applyState(owner, "A", row(2, "#go", said(4, "four"), said(5, "five")))
	if len(alerts) != 1 {
		t.Fatal("alerted when muted", alerts)
	}
	// A window that rolled on counts what fell off the front.
	before := alpha.State.Buffer("#go").Dropped
	applyState(owner, "A", row(2, "#go", said(5, "five"), said(6, "six")))
	if alpha.State.Buffer("#go").Dropped <= before {
		t.Fatal("rolling window not counted")
	}
	// A network that goes and comes back shows again.
	applyState(owner, "A")
	if len(m.Children(owner)) != 0 {
		t.Fatal("networks left")
	}
	applyState(owner, "A", row(2, "#go", said(6, "six")))
	if len(m.Children(owner)) != 1 {
		t.Fatal("network did not return")
	}
	// A restarted host starts over, and its first window raises no alert.
	sofar := len(alerts)
	old := m.Children(owner)[0]
	applyState(owner, "B", row(2, "#go", said(1, "again")))
	if c := m.Children(owner); len(c) != 1 || c[0] == old || !slices.Equal(bufferText(c[0], "#go"), []string{"again"}) {
		t.Fatal("host restart")
	}
	if len(alerts) != sofar {
		t.Fatal("alerted for a new epoch's first window", alerts)
	}
}

func TestGuestHostRestartAndHostWindow(t *testing.T) {
	m, owner := offlineGuest(t)
	host := row(9, "Irkki", said(1, "host only"))
	host.Status, host.Host, host.Network = true, true, 8
	applyState(owner, "A", host, row(2, "#go"))
	if c := m.Children(owner); len(c) != 1 || c[0].Label() != "home / alpha" {
		t.Fatal("host window shown", len(c))
	}
	alpha := m.Children(owner)[0]
	members := func(nicks ...string) relayapi.Buffer {
		b := row(2, "#go")
		for _, nick := range nicks {
			b.Members = append(b.Members, relayapi.Member{Nick: nick})
		}
		return b
	}
	applyState(owner, "A", members("ann", "bob"))
	applyState(owner, "A", members())
	if len(alpha.State.Roster.Members("#go")) != 0 {
		t.Fatal("members left")
	}
}

func TestGuestDisconnects(t *testing.T) {
	networks := []webbridge.Network{{ID: 1, Name: "alpha", Buffers: []webbridge.Buffer{{ID: 2, Target: 4, Name: "#go", Lines: []webbridge.Line{hostLine(1, "<ann> one")}}}}}
	for _, byHost := range []bool{true, false} {
		_, s := startGuestHost(t, networks)
		m := NewManager()
		owner := connectGuest(t, m, s.URL, guestPassword)
		waitState(t, m, "the channel", func() bool { return len(m.Children(owner)) == 1 && len(s.Clients()) == 1 })
		if byHost {
			id, _, _ := strings.Cut(s.Clients()[0], " ")
			if !s.Disconnect(id) {
				t.Fatal("no such guest", s.Clients())
			}
			waitState(t, m, "no retry", func() bool { return owner.Status == "Offline · disconnected by the host" })
		} else {
			s.Stop()
			waitState(t, m, "a retry", func() bool { return owner.Phase() == PhaseReconnecting })
		}
		m.Lock()
		child := m.Children(owner)[0]
		if child.Ready || child.Client != nil || child.guest != nil || !slices.Equal(bufferText(child, "#go"), []string{"<ann> one"}) {
			t.Fatal("after the drop", byHost, child.Ready)
		}
		m.Unlock()
	}
}

func (h guestHost) Send(_ context.Context, s webbridge.Send) error {
	if s.Text == "long" && !s.Confirmed {
		return webbridge.ErrConfirm
	}
	h.sent <- s
	return nil
}

func TestGuestSends(t *testing.T) {
	chat := webbridge.Buffer{ID: 2, Target: 4, Name: "#go", Members: []webbridge.Member{{Nick: "ann"}}}
	other := webbridge.Buffer{ID: 3, Target: 5, Name: "#rust"}
	h, s := startGuestHost(t, []webbridge.Network{{ID: 1, Name: "alpha", Buffers: []webbridge.Buffer{chat, other}}})
	m := NewManager()
	owner := connectGuest(t, m, s.URL, guestPassword)
	var alpha *Network
	waitState(t, m, "the channels", func() bool {
		if c := m.Children(owner); len(c) == 1 {
			alpha = c[0]
		}
		return alpha != nil && len(alpha.Buffers()) == 3
	})
	got := func() webbridge.Send {
		t.Helper()
		select {
		case send := <-h.sent:
			return send
		case <-time.After(3 * time.Second):
			t.Fatal("nothing sent")
			return webbridge.Send{}
		}
	}
	m.Lock()
	client := alpha.Client
	say, err := alpha.GuestSend("#go", "waves", true, 0)
	m.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if err := say(); err != nil {
		t.Fatal(err)
	}
	if send := got(); send.Target != 4 || send.Text != "waves" || !send.Action {
		t.Fatal(send)
	}
	if _, err := client.SendChat("#go", " /part", false); err == nil {
		t.Fatal("a command went out as a message")
	}
	_, err = client.SendChat("#go", "long", false)
	var confirm *ConfirmError
	if !errors.As(err, &confirm) || !errors.Is(err, webbridge.ErrConfirm) {
		t.Fatal("no confirmation asked", err)
	}
	m.Lock()
	later, err := alpha.GuestSend("#go", "too late", false, 0)
	m.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	// The host rebinds the channel. Nothing typed before may follow it.
	chat.Target = 40
	h.Publish([]webbridge.Network{{ID: 1, Name: "alpha", Buffers: []webbridge.Buffer{chat, other}}})
	waitState(t, m, "the rebind", func() bool { return alpha.chatFor("#go").binding == 40 })
	if later() == nil || confirm.Send() == nil {
		t.Fatal("sent to a channel that changed")
	}
	select {
	case send := <-h.sent:
		t.Fatal("sent", send)
	default:
	}
	// Closing a channel closes it on the host.
	m.Lock()
	alpha.CloseBuffer("#rust")
	m.Unlock()
	select {
	case a := <-h.reads:
		if a.Kind != "close" || a.Target != 5 {
			t.Fatal(a)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("not closed on the host")
	}
	if _, err := client.SendChat("ann", "hello", false); err == nil {
		if send := got(); send.Peer != "ann" || send.Target != 40 {
			t.Fatal(send)
		}
	} else {
		t.Fatal(err)
	}
	if _, err := client.SendChat("nobody", "hello", false); err == nil {
		t.Fatal("messaged someone the host can't see")
	}
}

// Two chats changing names in one update must not trade views or transcripts.
func TestGuestRenames(t *testing.T) {
	m, owner := offlineGuest(t)
	views := map[string]string{"ann": "draft to ann", "bob": "draft to bob"}
	m.OnRelayRename = func(_ *Network, before, after string) {
		if v, ok := views[before]; ok {
			delete(views, before)
			views[after] = v
		}
	}
	private := func(id uint64, name string, lines ...relayapi.Line) relayapi.Buffer {
		b := row(id, name, lines...)
		b.Private = true
		return b
	}
	applyState(owner, "A", private(2, "ann", said(1, "from the first")), private(3, "bob", said(2, "from the second")))
	alpha := m.Children(owner)[0]
	m.SetViewing(alpha, "ann")
	applyState(owner, "A", private(2, "bob", said(1, "from the first")), private(3, "carl", said(2, "from the second")))
	if views["bob"] != "draft to ann" || views["carl"] != "draft to bob" || len(views) != 2 {
		t.Fatal(views)
	}
	if _, viewing := m.Viewing(); viewing != "bob" {
		t.Fatal("viewing", viewing)
	}
	if !slices.Equal(bufferText(alpha, "bob"), []string{"from the first"}) || !slices.Equal(bufferText(alpha, "carl"), []string{"from the second"}) || len(alpha.Buffers()) != 3 {
		t.Fatal(alpha.Buffers(), bufferText(alpha, "bob"), bufferText(alpha, "carl"))
	}
}

func TestGuestLocalChats(t *testing.T) {
	m, owner := offlineGuest(t)
	private := func(lines ...relayapi.Line) relayapi.Buffer {
		b := row(3, "ann", lines...)
		b.Private = true
		return b
	}
	applyState(owner, "A", row(2, "#go"))
	alpha := m.Children(owner)[0]
	// One opened here stays until the host shares it.
	alpha.opened = map[string]bool{alpha.Fold("bob"): true}
	alpha.State.Buffer("bob")
	applyState(owner, "A", row(2, "#go", said(1, "one")))
	if !slices.Contains(alpha.Buffers(), "bob") {
		t.Fatal("opened chat dropped")
	}
	alpha.CloseBuffer("bob")
	if slices.Contains(alpha.Buffers(), "bob") {
		t.Fatal("not closed")
	}
	applyState(owner, "A", row(2, "#go"), private(said(2, "hi")))
	// What was muted stays muted on a restarted host.
	alpha.SetFlag("#go", core.FlagMute, true)
	applyState(owner, "B", row(2, "#go"))
	if c := m.Children(owner)[0]; c == alpha || !c.Muted("#go") {
		t.Fatal("mute lost")
	}
}

func TestGuestPartAndSender(t *testing.T) {
	chat := webbridge.Buffer{ID: 2, Target: 4, Name: "#go"}
	h, s := startGuestHost(t, []webbridge.Network{{ID: 1, Name: "alpha", Buffers: []webbridge.Buffer{chat}}})
	m := NewManager()
	owner := connectGuest(t, m, s.URL, guestPassword)
	var alpha *Network
	waitState(t, m, "the channel", func() bool {
		if c := m.Children(owner); len(c) == 1 {
			alpha = c[0]
		}
		return alpha != nil && len(alpha.Buffers()) == 2
	})
	m.Lock()
	client := alpha.Client
	paste, err := alpha.GuestSender("#go", 0)
	m.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	// A reason that looks like a channel leaves the channel it was given for.
	if err := client.Part("#go", "#rust is better"); err != nil {
		t.Fatal(err)
	}
	select {
	case a := <-h.reads:
		if a.Kind != "part" || a.Name != "#go" || a.Args != "#rust is better" {
			t.Fatal(a)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no part")
	}
	if err := paste("one"); err != nil {
		t.Fatal(err)
	}
	chat.Target = 40
	h.Publish([]webbridge.Network{{ID: 1, Name: "alpha", Buffers: []webbridge.Buffer{chat}}})
	waitState(t, m, "the rebind", func() bool { return alpha.chatFor("#go").binding == 40 })
	if paste("two") == nil {
		t.Fatal("paste followed a changed channel")
	}
}

// Settings stay with a chat that changes name, and a host whose clock is behind
// this one still has its new lines counted.
func TestGuestMuteAndClock(t *testing.T) {
	m, owner := offlineGuest(t)
	// A line keeps its time from one window to the next.
	behind := time.Now().Add(-2 * time.Minute)
	old := func(cursor uint64, text string) relayapi.Line {
		return relayapi.Line{Cursor: cursor, At: behind.Add(time.Duration(cursor) * time.Second), Text: text, Unread: true, Highlight: true}
	}
	private := func(name string, lines ...relayapi.Line) relayapi.Buffer {
		b := row(3, name, lines...)
		b.Private = true
		return b
	}
	applyState(owner, "A", row(2, "#go", old(1, "one")), private("ann"))
	alpha := m.Children(owner)[0]
	alpha.SetFlag("ann", core.FlagMute, true)
	alpha.Notice("#go", "a local note")
	alpha.MarkRead("#go")
	applyState(owner, "A", row(2, "#go", old(1, "one"), old(2, "two")), private("ann_"))
	if !alpha.Muted("ann_") || alpha.Muted("ann") {
		t.Fatal("mute did not follow the name")
	}
	if b := alpha.State.Buffer("#go"); b.Unread != 1 || b.Highlights != 1 {
		t.Fatal("new line counted as read", b.Unread, b.Highlights)
	}
}

// A line written for one chat must not follow the name to another.
func TestGuestBindingSurvivesNameSwap(t *testing.T) {
	m, owner := offlineGuest(t)
	applyState(owner, "A", row(2, "#go"), row(3, "#rust"))
	alpha := m.Children(owner)[0]
	alpha.Client = &guestClient{net: alpha}
	alpha.Ready = true
	owner.guest.share(alpha)
	want := alpha.GuestBinding("#go")
	applyState(owner, "A", row(2, "#rust"), row(3, "#go"))
	owner.guest.share(alpha)
	if want == 0 || alpha.GuestBinding("#go") == want {
		t.Fatal("binding", want, alpha.GuestBinding("#go"))
	}
	if _, err := alpha.GuestSend("#go", "hello", false, want); err == nil {
		t.Fatal("message followed the name")
	}
	if _, err := alpha.GuestSender("#go", want); err == nil {
		t.Fatal("paste followed the name")
	}
}

// A typing notice shows, leaves the lines alone and goes with the connection.
func TestGuestTyping(t *testing.T) {
	m, owner := offlineGuest(t)
	m.Prefs.ShowTyping = true
	b := row(2, "#go", said(1, "one"))
	applyState(owner, "A", b)
	alpha := m.Children(owner)[0]
	alpha.Ready = true
	entries := alpha.State.Buffer("#go").Entries
	b.Typing = "ann is typing\x02…"
	applyState(owner, "A", b)
	if got := alpha.TypingLine("#go", time.Now()); got != "ann is typing…" {
		t.Fatalf("%q", got)
	}
	if after := alpha.State.Buffer("#go").Entries; &after[0] != &entries[0] {
		t.Fatal("lines were rebuilt")
	}
	alpha.Ready = false
	if got := alpha.TypingLine("#go", time.Now()); got != "" {
		t.Fatal(got)
	}
}

func TestGuestNickSpelling(t *testing.T) {
	m, owner := offlineGuest(t)
	b := row(2, "#go")
	b.Members = []relayapi.Member{{Nick: "K"}, {Nick: "Ice"}}
	applyState(owner, "A", b)
	alpha := m.Children(owner)[0]
	for line, want := range map[string]string{"/kick k": "/kick K", "/voice ice": "/voice Ice"} {
		if got := alpha.memberSpelling("#go", line); got != want {
			t.Fatal(got, want)
		}
	}
}

// Only the host's own connections are joined by asking the host. A server
// inside a WeeChat or Injected connection has a group of its own.
func TestGuestJoinTargetKeepsToOwnNetworks(t *testing.T) {
	m, owner := offlineGuest(t)
	status := row(2, "alpha")
	status.Status, status.Target = true, 0
	applyState(owner, "A", status)
	alpha := m.Children(owner)[0]
	alpha.Client = &guestClient{net: alpha}
	alpha.Ready = true
	owner.guest.share(alpha)
	if _, ok := alpha.HostJoinTarget(); ok {
		t.Fatal("asked for a group of another connection")
	}
}

// A refused request for older lines is not repeated by scrolling, and a closed
// host window stays closed over a reconnect.
func TestGuestFailedHistoryAndClosedWindow(t *testing.T) {
	m, n := offlineGuest(t)
	applyState(n, "e1", row(10, "#go", said(5, "<ann> hi")))
	var child *Network
	for _, c := range m.Children(n) {
		child = c
	}
	child.Ready = true
	c := child.chatFor("#go")
	c.more = true
	if !child.CanLoadOlder("#go") {
		t.Fatal("no older lines to ask for")
	}
	c.failed = 5
	if child.CanLoadOlder("#go") {
		t.Error("would ask again")
	}
	if !child.CanRequestOlder("#go") {
		t.Error("/history can't try again")
	}
	n.Hidden[n.Fold(HostWindow)] = true
	n.reset(n.Profile)
	if !n.IsHidden(HostWindow) {
		t.Error("the window came back")
	}
}
