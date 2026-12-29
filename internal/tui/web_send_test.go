//go:build !noweb

package tui

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/webbridge"
)

type webRelay struct {
	relay.Session
	allowed bool
	sent    chan string
}

func (r *webRelay) APIScopeAllowed(scope string) bool { return r.allowed && scope == "send" }
func (r *webRelay) Close() error                      { return nil }
func (r *webRelay) Read(relay.ID) error               { return nil }
func (r *webRelay) Input(id relay.ID, text string) error {
	r.sent <- fmt.Sprintf("%d:%s", id, text)
	return nil
}

func TestBrowserRelaySend(t *testing.T) {
	for _, backend := range []string{"weechat", "injected-api"} {
		t.Run(backend, func(t *testing.T) {
			a, n := workflowFixture(t)
			r := &webRelay{allowed: true, sent: make(chan string, 10)}
			const name = "irc.network.#go"
			n.profile.Backend = backend
			n.relay = r
			n.status = "connected"
			n.remote = map[string]relay.ID{name: 8}
			n.ids = map[relay.ID]string{8: name}
			n.rememberMetadata(relay.Buffer{Name: name, ID: 8, Local: map[string]string{"type": "channel", "plugin": "irc", "server": "network", "nick": "me", "channel": "#go"}})
			n.state.Buffer(name)
			n.state.Roster.ReplaceMembers(name, []irc.Member{{Nick: "me"}})
			a.input.SetText("terminal draft")
			a.startWebView()
			v := a.web
			snap := webSnapshot(t, v)
			row := snap.Networks[0]
			b := row.Buffers[0]
			if b.OwnNick != "me" {
				t.Fatalf("relay composer nick: %q", b.OwnNick)
			}
			runSim(t, a)
			msg := webbridge.Send{Network: row.ID, Buffer: b.ID, Target: b.Target, Text: "hi", Action: true}
			if err := v.Send(t.Context(), msg); err != nil {
				t.Fatal(err)
			}
			if got := <-r.sent; got != "8:/me hi" {
				t.Fatal(got)
			}
			msg.Action = false
			if err := v.Send(t.Context(), msg); err != nil {
				t.Fatal(err)
			}
			if got := <-r.sent; got != "8:hi" {
				t.Fatal(got)
			}
			join := webbridge.Action{Kind: "join", Network: row.ID, Buffer: b.ID, Target: b.Target, Name: "#other"}
			if err := v.Act(t.Context(), join); err != nil {
				t.Fatal(err)
			}
			if got := <-r.sent; got != "8:/join #other" {
				t.Fatal(got)
			}
			part := webbridge.Action{Kind: "part", Network: row.ID, Buffer: b.ID, Target: b.Target}
			if err := v.Act(t.Context(), part); err != nil {
				t.Fatal(err)
			}
			if got := <-r.sent; got != "8:/part" {
				t.Fatal(got)
			}
			change := webbridge.Action{Kind: "nick", Network: row.ID, Buffer: b.ID, Target: b.Target, Name: "testnick"}
			if err := v.Act(t.Context(), change); err != nil {
				t.Fatal(err)
			}
			if got := <-r.sent; got != "8:/nick testnick" {
				t.Fatal(got)
			}
			change.Kind, change.Name = "voice", "ann"
			a.ui.QueueUpdate(func() { n.state.Roster.ReplaceMembers(name, []irc.Member{{Nick: "me"}, {Nick: "ann"}}) })
			if !errors.Is(v.Act(t.Context(), change), webbridge.ErrTarget) {
				t.Fatal("non-operator allowed")
			}
			a.ui.QueueUpdate(func() { n.state.Roster.ReplaceMembers(name, []irc.Member{{Nick: "me", Prefix: "@"}, {Nick: "ann"}}) })
			if err := v.Act(t.Context(), change); err != nil {
				t.Fatal(err)
			}
			if got := <-r.sent; got != "8:/mode #go +v ann" {
				t.Fatal(got)
			}
			for _, bad := range []string{"/quit", " /msg alice hi", "//raw", "a\n/quit"} {
				invalid := msg
				invalid.Text = bad
				if !errors.Is(v.Send(t.Context(), invalid), webbridge.ErrText) {
					t.Fatal(bad)
				}
			}
			reject := func() {
				t.Helper()
				if err := v.Send(t.Context(), msg); !errors.Is(err, webbridge.ErrTarget) {
					t.Fatal("accepted stale send", err)
				}
			}
			msg.Network++
			reject()
			msg.Network--
			if backend == "injected-api" {
				a.ui.QueueUpdate(func() { r.allowed = false })
				reject()
				a.ui.QueueUpdate(func() { r.allowed = true })
			}
			a.ui.QueueUpdate(func() { n.remote[name] = 9 })
			if !errors.Is(v.Act(t.Context(), join), webbridge.ErrTarget) || !errors.Is(v.Act(t.Context(), part), webbridge.ErrTarget) {
				t.Fatal("action reached rebound relay")
			}
			reject()
			a.ui.QueueUpdate(func() { n.remote[name] = 8; n.generation++ })
			reject()
			a.ui.QueueUpdate(func() { n.generation--; n.state.Roster.ReplaceMembers(name, nil) })
			reject()
			a.ui.QueueUpdate(func() {
				if a.input.GetText() != "terminal draft" || a.selected.name != "Server" || len(r.sent) != 0 {
					t.Error("unexpected terminal or relay changes")
				}
			})
		})
	}
}

func TestBrowserDirectSend(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	wire := make(chan string, 8)
	go func() {
		c, err := listener.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(20 * time.Second))
		scan := bufio.NewScanner(c)
		for scan.Scan() {
			line := scan.Text()
			switch {
			case strings.HasPrefix(line, "CAP LS"):
				fmt.Fprint(c, ":s CAP * LS :echo-message draft/read-marker\r\n")
			case strings.HasPrefix(line, "CAP REQ"):
				fmt.Fprint(c, ":s CAP me ACK :echo-message draft/read-marker\r\n")
			case line == "CAP END":
				fmt.Fprint(c, ":s 001 me :Welcome\r\n")
			case line == "JOIN #go":
				fmt.Fprint(c, ":me JOIN #go\r\n:s 353 me = #go :me ann\r\n:s 366 me #go :end\r\n")
			case strings.HasPrefix(line, "JOIN "), strings.HasPrefix(line, "PART "), strings.HasPrefix(line, "MARKREAD #go "):
				wire <- line
			case line == "WHOIS ann":
				fmt.Fprint(c, ":s 311 me bob other hidden * :Other User\r\n:s 311 me ann user host * :Ann Example\r\n:s 318 me ann :end\r\n")
			case strings.HasPrefix(line, "PRIVMSG "):
				wire <- line
				fmt.Fprintf(c, "@msgid=echo :me!u@host %s\r\n", line)
			}
		}
	}()
	a := newApp()
	runSim(t, a)
	var v *webView
	a.ui.QueueUpdateDraw(func() {
		a.connect(core.Profile{ID: "web-test", Name: "Local", Address: listener.Addr().String(), Nick: "me", DisableTLS: true, Channels: []string{"#go"}}, "", "")
		a.startWebView()
		v = a.web
	})
	var m webbridge.Send
	waitSim(t, a, func() bool {
		for _, n := range v.previous {
			for _, b := range n.Buffers {
				if b.Name == "#go" && b.Target != 0 {
					if b.OwnNick != "me" {
						t.Fatalf("direct composer nick: %q", b.OwnNick)
					}
					m = webbridge.Send{Network: n.ID, Buffer: b.ID, Target: b.Target, Text: "hello 🙂"}
					return true
				}
			}
		}
		return false
	})
	long := m
	long.Text = strings.Repeat("🙂", 250)
	if err := v.Send(t.Context(), long); !errors.Is(err, webbridge.ErrConfirm) {
		t.Fatal("long send", err)
	}
	if err := v.Send(t.Context(), m); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-wire:
		if got != "PRIVMSG #go :hello 🙂" {
			t.Fatal(got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no upstream send")
	}
	waitSim(t, a, func() bool {
		b := a.networks[0].state.Buffer("#go")
		count := 0
		for _, e := range b.Entries {
			if e.Text == "<me> hello 🙂" {
				count++
			}
		}
		return count == 1 && len(a.networks[0].pending["#go"]) == 0
	})
	expect := func(prefix string) {
		t.Helper()
		select {
		case got := <-wire:
			if !strings.HasPrefix(got, prefix) {
				t.Fatalf("got %q, want %q", got, prefix)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("no %q", prefix)
		}
	}
	row := webSnapshot(t, v).Networks[0]
	join := webbridge.Action{Kind: "join", Network: row.ID, Target: row.JoinTarget, Name: "#other"}
	if err := v.Act(t.Context(), join); err != nil {
		t.Fatal(err)
	}
	expect("JOIN #other")
	lookup := webbridge.Action{Kind: "whois", Network: row.ID, Buffer: m.Buffer, Target: m.Target, Name: "ann"}
	lines, err := v.Whois(t.Context(), lookup)
	if err != nil || len(lines) != 1 || lines[0] != "user@host · Ann Example" {
		t.Fatal(lines, err)
	}
	a.ui.QueueUpdateDraw(func() {
		n := a.networks[0]
		a.selected = selection{n, "Server"}
		n.state.Buffer("#go").Append("unread")
		n.state.Buffer("hidden").Append("existing private")
		a.render()
	})
	read := webbridge.Action{Kind: "read", Network: row.ID, Buffer: m.Buffer}
	b, _ := webSnapshot(t, v).Lookup(m.Network, m.Buffer)
	before := b.Unread
	read.Target = b.ReadTarget
	a.ui.QueueUpdateDraw(func() {
		b := a.networks[0].state.Buffer("#go")
		b.Append("later")
		b.Add(core.Entry{Kind: core.EventMode, Text: "+m", At: time.Now()})
	})
	if !errors.Is(v.Act(t.Context(), read), webbridge.ErrTarget) {
		t.Fatal("stale read accepted")
	}
	a.ui.QueueUpdateDraw(func() { a.render() })
	b, _ = webSnapshot(t, v).Lookup(m.Network, m.Buffer)
	if b.Unread != before+1 || b.ReadTarget == read.Target {
		t.Fatalf("before %d, after %+v", before, b)
	}
	read.Target = b.ReadTarget
	if err := v.Act(t.Context(), read); err != nil {
		t.Fatal(err)
	}
	expect("MARKREAD #go timestamp=")
	b, _ = webSnapshot(t, v).Lookup(m.Network, m.Buffer)
	if b.Unread != 0 || b.ReadTarget != 0 || b.ReadAt.IsZero() {
		t.Fatal("read not reflected")
	}
	first := m
	first.Peer, first.Text = "hidden", "first"
	if !errors.Is(v.Send(t.Context(), first), webbridge.ErrTarget) {
		t.Fatal("messaged a hidden chat")
	}
	first.Peer = "ann"
	long.Peer = "ann"
	if !errors.Is(v.Send(t.Context(), long), webbridge.ErrConfirm) {
		t.Fatal("long private message sent without confirmation")
	}
	for _, item := range webSnapshot(t, v).Networks[0].Buffers {
		if item.Private {
			t.Fatal("private chat opened before length confirmation")
		}
	}
	if err := v.Send(t.Context(), first); err != nil {
		t.Fatal(err)
	}
	expect("PRIVMSG ann :first")
	query := webbridge.Action{Kind: "query", Network: row.ID, Buffer: m.Buffer, Target: m.Target, Name: "ann"}
	if err := v.Act(t.Context(), query); err != nil {
		t.Fatal(err)
	}
	var peer webbridge.Buffer
	for _, item := range webSnapshot(t, v).Networks[0].Buffers {
		if item.Name == "hidden" {
			t.Fatal("terminal private exposed")
		}
		if item.Private {
			peer = item
		}
	}
	if peer.Name != "ann" || peer.Target == 0 {
		t.Fatal("query not opened", peer)
	}
	dm := webbridge.Send{Network: row.ID, Buffer: peer.ID, Target: peer.Target, Text: "hey"}
	if err := v.Send(t.Context(), dm); err != nil {
		t.Fatal(err)
	}
	expect("PRIVMSG ann :hey")
	a.ui.QueueUpdateDraw(func() {
		n := a.networks[0]
		if a.selected.name != "Server" {
			t.Error("browser changed terminal selection")
		}
		n.state.Buffer("ann").Add(core.Entry{Lock: otr.LockVerified, Text: "protected"})
		a.render()
	})
	if _, ok := webSnapshot(t, v).Lookup(row.ID, peer.ID); ok {
		t.Fatal("protected query visible")
	}
	if !errors.Is(v.Send(t.Context(), dm), webbridge.ErrTarget) {
		t.Fatal("protected query writable")
	}
	if !errors.Is(v.Act(t.Context(), query), webbridge.ErrTarget) {
		t.Fatal("reopened protected query")
	}
	part := webbridge.Action{Kind: "part", Network: row.ID, Buffer: m.Buffer, Target: m.Target}
	if err := v.Act(t.Context(), part); err != nil {
		t.Fatal(err)
	}
	expect("PART #go")
	a.ui.QueueUpdate(func() { a.networks[0].generation++ })
	for _, action := range []webbridge.Action{join, part} {
		if !errors.Is(v.Act(t.Context(), action), webbridge.ErrTarget) {
			t.Fatal("stale action accepted")
		}
	}
	if len(wire) != 0 {
		t.Fatal("unexpected send")
	}
}

func TestBrowserRelayQuery(t *testing.T) {
	for _, backend := range []string{"injected-api", "weechat"} {
		t.Run(backend, func(t *testing.T) {
			a, n := workflowFixture(t)
			r := &webRelay{allowed: true, sent: make(chan string, 10)}
			n.profile.Backend = backend
			n.relay = r
			n.status = "connected"
			n.remote = map[string]relay.ID{}
			n.ids = map[relay.ID]string{}
			meta := func(id relay.ID, server, kind, target string) relay.Buffer {
				return relay.Buffer{ID: id, Name: "irc." + server + "." + target, Local: map[string]string{"type": kind, "plugin": "irc", "server": server, "nick": "me", "channel": target}}
			}
			channel := meta(8, "net", "channel", "#go")
			a.relayBuffer(n, channel)
			n.state.Roster.ReplaceMembers(channel.Name, []irc.Member{{Nick: "me"}, {Nick: "ann"}})
			a.relayBuffer(n, meta(9, "other", "private", "ann"))
			a.startWebView()
			v := a.web
			row := webSnapshot(t, v).Networks[0]
			if !row.CanQuery || len(row.Buffers) != 1 {
				t.Fatal(row)
			}
			b := row.Buffers[0]
			runSim(t, a)
			op := webbridge.Action{Network: row.ID, Buffer: b.ID, Target: b.Target, Kind: "query", Name: "ann"}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			expect := func(want string) {
				t.Helper()
				select {
				case got := <-r.sent:
					if got != want {
						t.Fatalf("got %q want %q", got, want)
					}
				case <-ctx.Done():
					t.Fatal("missing", want)
				}
			}
			done := make(chan error, 1)
			go func() { done <- v.Act(ctx, op) }()
			expect("8:/query ann")
			peer := meta(10, "net", "private", "ann")
			peer.Lines = []relay.Line{{ID: 1, Displayed: true, Message: "old transcript"}}
			a.ui.QueueUpdateDraw(func() { a.relayBuffer(n, peer); a.render() })
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			row = webSnapshot(t, v).Networks[0]
			if len(row.Buffers) != 2 {
				t.Fatal(row.Buffers)
			}
			dm := row.Buffers[1]
			if !dm.Private || dm.Label != "ann" || dm.Group != b.Group || dm.Target == 0 || len(dm.Lines) != 0 {
				t.Fatal(dm)
			}
			msg := webbridge.Send{Network: row.ID, Buffer: dm.ID, Target: dm.Target, Text: "hey"}
			if err := v.Send(ctx, msg); err != nil {
				t.Fatal(err)
			}
			expect("10:hey")
			a.ui.QueueUpdateDraw(func() {
				buf := n.state.Buffer(peer.Name)
				buf.Add(core.Entry{ID: "relay:2", Text: "late replay"})
				buf.Add(core.Entry{ID: "relay:3", Text: "live reply", Live: true})
				a.render()
			})
			dm, _ = webSnapshot(t, v).Lookup(row.ID, dm.ID)
			if len(dm.Lines) != 1 || dm.Lines[0].Text != "live reply" {
				t.Fatal(dm.Lines)
			}
			first := webbridge.Send{Network: row.ID, Buffer: b.ID, Target: b.Target, Peer: "ann", Text: "again"}
			if err := v.Send(ctx, first); err != nil {
				t.Fatal(err)
			}
			expect("10:again")
			a.ui.QueueUpdateDraw(func() {
				n.state.Buffer(peer.Name).Add(core.Entry{Text: "protected", Lock: otr.LockVerified})
				a.render()
			})
			if _, ok := webSnapshot(t, v).Lookup(row.ID, dm.ID); ok {
				t.Fatal("protected buffer exposed")
			}
			if !errors.Is(v.Send(ctx, msg), webbridge.ErrTarget) {
				t.Fatal("sent after protection")
			}
		})
	}
}

func TestBrowserBouncerQuery(t *testing.T) {
	for _, kind := range []string{"soju", "znc"} {
		t.Run(kind, func(t *testing.T) {
			a, n := workflowFixture(t)
			n.status = "connected"
			n.irc = &irc.Client{}
			n.profile.Bouncer = kind
			n.profile.NetworkID = "network"
			n.state.Buffer("#go")
			n.state.Roster.ReplaceMembers("#go", []irc.Member{{Nick: "me"}, {Nick: "ann"}})
			a.startWebView()
			v := a.web
			row := webSnapshot(t, v).Networks[0]
			if !row.CanQuery {
				t.Fatal("query unavailable on bound network")
			}
			b := row.Buffers[0]
			runSim(t, a)
			t.Cleanup(func() { a.ui.QueueUpdate(func() { n.irc = nil }) })
			op := webbridge.Action{Network: row.ID, Buffer: b.ID, Target: b.Target, Kind: "query", Name: "ann"}
			if err := v.Act(t.Context(), op); err != nil {
				t.Fatal(err)
			}
			a.ui.QueueUpdateDraw(func() {
				msg := irc.Message{Command: "PRIVMSG", Prefix: "ann!user@host", Params: []string{"me", "old message"}}
				n.state.PlaybackMessage(msg, true)
				msg.Params[1] = "new message"
				n.state.Message(msg, false)
				a.render()
			})
			row = webSnapshot(t, v).Networks[0]
			if len(row.Buffers) != 2 {
				t.Fatal(row)
			}
			dm := row.Buffers[1]
			if !dm.Private || dm.Target == 0 || len(dm.Lines) != 1 || dm.Unread != 1 || !strings.Contains(dm.Lines[0].Text, "new message") {
				t.Fatal(dm)
			}
			a.ui.QueueUpdateDraw(func() { n.generation++; a.render() })
			if _, ok := webSnapshot(t, v).Lookup(row.ID, dm.ID); ok {
				t.Fatal("query survived reconnect")
			}
		})
	}
}
