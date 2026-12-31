//go:build !noweb

package tui

import (
	"slices"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
)

func TestRelayViewServerBuffers(t *testing.T) {
	a, n := workflowFixture(t)
	n.state.Buffer("Server").Add(core.Entry{Text: "shared", Upstream: true})
	n.state.Buffer("Server").Append("host only")
	for _, backend := range []string{"weechat", "injected-api"} {
		r := &network{profile: core.Profile{Backend: backend}, state: core.NewState("me"), remote: map[string]relay.ID{}}
		a.networks = append(a.networks, r)
		r.rememberMetadata(relay.Buffer{Name: "irc.server.net", Local: map[string]string{"plugin": "irc", "type": "server", "server": "net"}})
		r.state.Buffer("irc.server.net").Add(core.Entry{Text: "shared", Upstream: true})
		r.state.Buffer("irc.server.net").Append("host only")
		r.state.Buffer("irc.server.net").Add(core.Entry{Text: "[OTR] notice", Upstream: true})
	}
	n.state.Buffer("Server").Add(core.Entry{Text: "ann CTCP request: VERSION", Upstream: true, Personal: true})
	control := &network{profile: core.Profile{Bouncer: "soju"}, state: core.NewState("me")}
	control.state.Buffer("Server").Add(core.Entry{Text: "control login", Upstream: true})
	a.networks = append(a.networks, control)

	v := a.newWebView()
	v.status = true
	v.publish()
	var found int
	for _, row := range v.previous {
		for _, b := range row.Buffers {
			if !b.Status {
				continue
			}
			found++
			if b.Target != 0 || b.ReadTarget != 0 || len(b.Lines) != 1 || b.Lines[0].Text != "shared" {
				t.Error(row.Name, b)
			}
		}
	}
	// A listener that shares private chats sends what people wrote too.
	v.chats = true
	v.publish()
	if got := v.previous[0].Buffers[0].Lines; len(got) != 2 {
		t.Error("personal line", got)
	}
	// The host is disconnected, and each server buffer is still there.
	if found != 3 {
		t.Fatal("server buffers", found)
	}
}

func TestKeepLocalAcrossClocks(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	hosted := func(cursor uint64, seconds int) core.Entry {
		return core.Entry{RelayCursor: cursor, At: at.Add(time.Duration(seconds) * time.Second), Text: "host"}
	}
	for _, skew := range []time.Duration{-10 * time.Minute, 0, 10 * time.Minute} {
		reply := core.Entry{At: at.Add(time.Second + skew), Text: "reply"}
		window := keepLocal([]core.Entry{hosted(1, 0), hosted(2, 5)}, []core.Entry{hosted(1, 0), reply})
		// A second window must leave the order alone.
		window = keepLocal([]core.Entry{hosted(1, 0), hosted(2, 5), hosted(3, 9)}, window)
		b := core.NewState("me").Buffer("x")
		b.ReplaceRemoteWindow(window)
		var got []string
		for _, e := range b.Entries {
			got = append(got, e.Text)
		}
		if !slices.Equal(got, []string{"host", "reply", "host", "host"}) {
			t.Error(skew, got)
		}
	}
}

func TestKeepLocalOrder(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	line := func(cursor uint64, seconds int, text string) core.Entry {
		return core.Entry{RelayCursor: cursor, At: at.Add(time.Duration(seconds) * time.Second), Text: text}
	}
	h3, h5, h6, h7 := line(3, 3, "h3"), line(5, 5, "h5"), line(6, 8, "h6"), line(7, 9, "h7")
	reply := line(0, 6, "a")
	texts := func(entries []core.Entry) (out []string) {
		b := core.NewState("me").Buffer("x")
		b.ReplaceRemoteWindow(entries)
		for _, e := range b.Entries {
			out = append(out, e.Text)
		}
		return out
	}
	// The line a reply followed leaves the window, and paging brings it back.
	slid := keepLocal([]core.Entry{h6, h7}, []core.Entry{h5, reply, h6})
	paged := keepLocal([]core.Entry{h3, h5, h6, h7}, slid)
	if got := texts(paged); !slices.Equal(got, []string{"h3", "h5", "a", "h6", "h7"}) {
		t.Error("paged", got)
	}
	// Two replies keep their order when the host's next line is stamped between them.
	two := keepLocal([]core.Entry{h3, line(4, 5, "h4")}, []core.Entry{h3, line(0, 4, "a"), line(0, 6, "b")})
	if got := texts(two); !slices.Equal(got, []string{"h3", "a", "b", "h4"}) {
		t.Error("two replies", got)
	}
	// A reply stays behind the line it followed when cursors aren't in order.
	late := []core.Entry{line(10, 1, "x"), line(12, 2, "y"), line(11, 3, "z")}
	out := keepLocal(late, append(slices.Clone(late), line(0, 4, "a")))
	if got := texts(out); !slices.Equal(got, []string{"x", "y", "z", "a"}) {
		t.Error("late line", got)
	}
}

type inputRecorder struct {
	relay.Session
	got chan relay.ID
}

func (r inputRecorder) Input(id relay.ID, _ string) error {
	r.got <- id
	return nil
}

func TestGuestScriptSkipsServerBuffer(t *testing.T) {
	a := newApp()
	t.Cleanup(a.cancel)
	got := make(chan relay.ID, 1)
	n := &network{profile: core.Profile{Backend: "irkki", ID: "remote:x"}, state: core.NewState("me"), relay: inputRecorder{got: got},
		remote: map[string]relay.ID{"status": 2, "go": 3}, remoteWindows: map[relay.ID]remoteWindow{2: {}, 3: {writable: true}},
		metadata: map[string]relay.Buffer{
			"status": {Local: map[string]string{"type": "server", "server_id": "1.0"}},
			"go":     {Local: map[string]string{"type": "channel", "server_id": "1.0"}},
		}}
	n.state.Buffer("status")
	n.state.Buffer("go")
	a.networks = []*network{n}
	for _, selected := range []string{"status", "go", "Server"} {
		a.selected = selection{n, selected}
		if !a.scriptRelayInput(n, a.relayCommandBuffer(n), "/away lunch") {
			t.Fatal("refused", selected)
		}
		select {
		case id := <-got:
			if id != 3 {
				t.Error(selected, "sent to", id)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("nothing sent", selected)
		}
	}
}

// Lines in our own name never reach guests, however the relay tags them.
func TestRelayOwnLinesStayHome(t *testing.T) {
	line := func(message string, tags ...string) core.Entry {
		return relayEntry(relay.Line{Prefix: "--", Message: message, Tags: tags}, true, "me")
	}
	if e := line("Notice -> NickServ: identify pw", "irc_notice", "nick_me"); e.Upstream || e.Author != "" {
		t.Error("own notice", e)
	}
	if e := line("identify pw", "irc_notice", "nick_me"); e.Upstream || e.Author != "" {
		t.Error("own notice without the arrow", e)
	}
	// Released WeeChat prints a private notice with "--" and the nick in the text.
	got := fromService([]core.Entry{line("NickServ: You are now identified", "irc_notice", "nick_NickServ"), line("identify pw", "nick_me")}, "nickserv")
	if len(got) != 1 || got[0].Text != "-- NickServ: You are now identified" {
		t.Error("service reply", got)
	}
}
