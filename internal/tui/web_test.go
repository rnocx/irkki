//go:build !noweb

package tui

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/webbridge"
)

func webSnapshot(t *testing.T, s webbridge.Session) webbridge.Snapshot {
	t.Helper()
	snap, err := s.Snapshot(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func TestWebTerminalParity(t *testing.T) {
	for readers := range 3 {
		t.Run(fmt.Sprintf("%d readers", readers), func(t *testing.T) {
			a, n := workflowFixture(t)
			n.status = "connected"
			b := n.state.Buffer("#go")
			n.state.Buffer("#other")
			if a.web != nil {
				t.Fatal("web enabled at startup")
			}
			var clients []webbridge.Session
			for range readers {
				clients = append(clients, a.startWebView())
			}
			defer a.stopWebView()
			a.ircMessage(n, live("ann", "#go", "hello"))
			a.render()
			if b.Unread != 1 || len(b.Entries) != 1 {
				t.Fatal(b)
			}
			var views []webbridge.Snapshot
			for i, c := range clients {
				snap := webSnapshot(t, c)
				views = append(views, snap)
				if snap.Networks[0].Buffers[i].Name != []string{"#go", "#other"}[i] {
					t.Fatal(snap)
				}
			}
			a.selectBuffer(selection{n, "#go"})
			a.selectBuffer(selection{n, "#other"})
			if b.Unread != 0 || b.ReadAt.IsZero() {
				t.Fatal("terminal read marker lost")
			}
			id := a.queuePending(n, "#go", "sent", false)
			b.Add(core.Entry{ID: id, Text: "<me> sent", At: time.Now(), Live: true})
			echo := live("me", "#go", "sent")
			echo.Tags = map[string]string{"msgid": "authoritative"}
			if !a.reconcilePending(n, echo) {
				t.Fatal("missing echo")
			}
			a.render()
			if len(b.Entries) != 2 || a.selected.name != "#other" || n.irc != nil || n.relay != nil {
				t.Fatal("terminal state changed")
			}
			for i, c := range clients {
				old := views[i].Networks[0]
				latest := webSnapshot(t, c)
				target, ok := latest.Lookup(old.ID, old.Buffers[i].ID)
				if !ok || target.Name != old.Buffers[i].Name {
					t.Fatal(latest)
				}
				got, _ := latest.Lookup(old.ID, old.Buffers[0].ID)
				if len(got.Lines) != 2 || got.Lines[1].Text != "<me> sent" || got.ReadAt != b.ReadAt || got.Unread != 0 || got.UnreadDepth != 0 {
					t.Fatal(got)
				}
				if len(old.Buffers[0].Lines) != 1 || old.Buffers[0].Unread != 1 || old.Buffers[0].UnreadDepth != 1 {
					t.Fatal("snapshot mutated")
				}
			}
			n.status = "disconnected"
			a.suspendConnectionBuffers(n)
			a.render()
			for _, c := range clients {
				row := webSnapshot(t, c).Networks[0]
				if row.Connected || len(row.Buffers) != 0 {
					t.Fatal(row)
				}
			}
			n.status = "connected"
			a.restoreConnectionBuffers(n)
			a.render()
			for i, c := range clients {
				old := views[i].Networks[0]
				if _, ok := webSnapshot(t, c).Lookup(old.ID, old.Buffers[0].ID); !ok {
					t.Fatal("lost ID on reconnect")
				}
			}
			n.closed = n.closed.Close(n.state.Roster, "#go")
			a.render()
			for i, c := range clients {
				old := views[i].Networks[0]
				if _, ok := webSnapshot(t, c).Lookup(old.ID, old.Buffers[0].ID); ok {
					t.Fatal("closed target visible")
				}
			}
			a.stopWebView()
			for _, c := range clients {
				if _, err := c.Snapshot(t.Context(), 0); !errors.Is(err, webbridge.ErrClosed) {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestWebScope(t *testing.T) {
	a, n := workflowFixture(t)
	n.profile.Password = "secret"
	n.secret = "secret"
	n.connectionError = "secret"
	n.joinKeys = map[string]string{"#go": "secret"}
	n.state.Buffer("Server").Append("secret")
	n.state.Buffer("alice").Append("secret")
	n.state.Buffer("#locked").Add(core.Entry{Lock: otr.LockVerified, Text: "secret"})
	b := n.state.Buffer("#go")
	b.Add(core.Entry{ID: "secret", Text: "  █   "})
	b.Add(core.Entry{Kind: core.EventMode, Text: "+k secret"})
	for _, backend := range []string{"weechat", "injected-api"} {
		r := &network{profile: core.Profile{Backend: backend}, state: core.NewState("me")}
		a.networks = append(a.networks, r)
		r.state.Buffer("#unknown").Append("secret")
		for _, kind := range []string{"channel", "private", "server"} {
			name := "irc.net." + kind
			r.rememberMetadata(relay.Buffer{Name: name, Local: map[string]string{"plugin": "irc", "type": kind, "password": "secret"}})
			if kind == "channel" {
				r.state.Buffer(name).Append("  █   ")
			} else {
				r.state.Buffer(name).Append("secret")
			}
		}
	}
	c := a.startWebView()
	defer a.stopWebView()
	snap := webSnapshot(t, c)
	data, err := json.Marshal(snap)
	if err != nil || strings.Contains(string(data), "secret") || len(snap.Networks) != 3 {
		t.Fatal(string(data), err)
	}
	for _, row := range snap.Networks {
		if len(row.Buffers) != 1 || len(row.Buffers[0].Lines) != 1 || row.Buffers[0].Lines[0].Text != "  █   " {
			t.Fatal(row)
		}
	}
}

func TestWebBouncerTargets(t *testing.T) {
	a, first := workflowFixture(t)
	first.profile.Bouncer = "soju"
	first.profile.ParentID = "parent"
	second := &network{profile: core.Profile{Bouncer: "znc", Name: "Network"}, state: core.NewState("me")}
	a.networks = append(a.networks, second)
	b := first.state.Buffer("#go")
	for i := range 110 {
		b.Append(fmt.Sprint(i))
	}
	second.state.Buffer("#go").Append("other network")
	c := a.startWebView()
	defer a.stopWebView()
	initial := webSnapshot(t, c)
	one, two := initial.Networks[0], initial.Networks[1]
	id := one.Buffers[0].ID
	if _, ok := initial.Lookup(two.ID, id); ok {
		t.Fatal("cross-network lookup succeeded")
	}
	if lines := one.Buffers[0].Lines; len(lines) != 100 || lines[0].Text != "10" {
		t.Fatal("unexpected preview window")
	}
	expanded, err := c.View(t.Context(), one.ID, id, 200)
	if err != nil {
		t.Fatal(err)
	}
	older, ok := expanded.Lookup(one.ID, id)
	if !ok || !one.Buffers[0].HasOlder || older.HasOlder || len(older.Lines) != 110 || older.Lines[0].Text != "0" {
		t.Fatal("history window")
	}
	older.Lines[0].Text = "mutated"
	again, err := c.View(t.Context(), one.ID, id, 200)
	if err != nil || again.Networks[0].Buffers[0].Lines[0].Text != "0" {
		t.Fatal("shared history changed")
	}
	a.selected = selection{second, "#go"}
	a.publishWebView()
	if webSnapshot(t, c).Revision != initial.Revision {
		t.Fatal("focus caused an update")
	}
	b.Name = "#new"
	a.publishWebView()
	if renamed, ok := webSnapshot(t, c).Lookup(one.ID, id); !ok || renamed.Name != "#new" {
		t.Fatal("lost target on rename")
	}
	first.state.Buffers = first.state.Buffers[:1]
	first.state.Buffer("#new")
	a.networks = a.networks[:1]
	a.publishWebView()
	latest := webSnapshot(t, c)
	if _, ok := latest.Lookup(one.ID, id); ok || len(latest.Networks) != 1 {
		t.Fatal("stale target", latest)
	}
}

func TestWebSidebarLabels(t *testing.T) {
	a, n := workflowFixture(t)
	n.state.Buffer("#first")
	n.state.Buffer("private")
	n.state.Buffer("#second")
	a.render()
	c := a.startWebView()
	defer a.stopWebView()
	row := webSnapshot(t, c).Networks[0]
	if len(row.Buffers) != 2 {
		t.Fatal(row)
	}
	for _, b := range row.Buffers {
		if b.Label != b.Name || b.Group != 0 {
			t.Fatal(b)
		}
	}
}

func TestWebRelaySidebar(t *testing.T) {
	a, n := workflowFixture(t)
	n.profile.Backend = "weechat"
	n.profile.WeeChat.FollowOrder = true
	for i, server := range []string{"Libera", "OFTC", "Libera"} {
		name := fmt.Sprintf("irc.%d", i)
		label := []string{"#general", "#general", "#chat"}[i]
		n.rememberMetadata(relay.Buffer{Name: name, Number: 3 - i, Local: map[string]string{"type": "channel", "plugin": "irc", "server": server, "channel": label}})
		n.state.Buffer(name)
	}
	c := a.startWebView()
	defer a.stopWebView()
	rows := webSnapshot(t, c).Networks[0].Buffers
	if len(rows) != 3 || rows[0].Label != "#chat" || rows[1].Server != "OFTC" || rows[2].Server != "Libera" || rows[0].Group == 0 || rows[0].Group != rows[2].Group || rows[0].Group == rows[1].Group {
		t.Fatal(rows)
	}
}

func TestWebModeEvents(t *testing.T) {
	entries := []core.Entry{
		{Kind: core.EventMode, Text: "* ann sets mode +v bob"},
		relayEntry(relay.Line{Prefix: "--", Message: "Mode #go [-v bob] by ann", Tags: []string{"irc_mode"}}, true, "me"),
		{Kind: core.EventMode, Text: "-- ann sets mode +ov bob sam"},
		{Kind: core.EventMode, Text: "+m"},
		{Kind: core.EventMode, Text: "* ann sets mode +vk bob secret"},
		{Kind: core.EventMode, Text: "* ann sets mode +v bob +k secret"},
		{Kind: core.EventMode, Text: "-- Mode #go [+k secret] by ann"},
		{Kind: core.EventMode, Text: "* ann sets mode -o+k joe secret"},
		{Kind: core.EventMode, Text: "unrecognized key secret"},
	}
	lines := webLines(entries, nil, false, false)
	if len(lines) != 4 {
		t.Fatal(lines)
	}
	for i, want := range []string{"ann sets mode +v bob", "Mode #go [-v bob] by ann", "ann sets mode +ov bob sam", "+m"} {
		if !lines[i].Mode || lines[i].Text != want {
			t.Fatal(lines[i])
		}
	}
}

func TestWebPresenceAndMembership(t *testing.T) {
	a, n := workflowFixture(t)
	n.status = "connected"
	a.visual.ShowTyping = true
	b := n.state.Buffer("#go")
	b.Add(core.Entry{Kind: core.EventJoin, Text: "* ann joined"})
	b.Add(core.Entry{Kind: core.EventMode, Text: "* op sets mode +v ann"})
	n.state.Roster.ReplaceMembers("#go", []irc.Member{{Nick: "ann", UserInfo: irc.UserInfo{Away: true}}})
	v := a.startWebView()
	defer a.stopWebView()
	a.ircMessage(n, tagmsg(t, "@+typing=active :ann!a@h TAGMSG #go"))
	a.render()
	snap := webSnapshot(t, v)
	item := snap.Networks[0].Buffers[0]
	if !item.Members[0].Away || !item.Lines[0].Membership || item.Lines[1].Membership || !item.Lines[1].Mode {
		t.Fatal(item)
	}
	if item.Typing != "ann is typing…" || !a.typingWatch.Load() {
		t.Fatal(item.Typing)
	}
	a.ircMessage(n, tagmsg(t, "@+typing=done :ann!a@h TAGMSG #go"))
	a.render()
	if got := webSnapshot(t, v).Networks[0].Buffers[0].Typing; got != "" {
		t.Fatal(got)
	}
}
