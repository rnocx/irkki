package session

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
)

func TestChannelListRelay(t *testing.T) {
	for _, tc := range []struct{ backend, command, row, empty string }{
		{"weechat", "/list -raw *", "\x1b[34m#Go\x1b[0m(3): IRC (tools): Go", "&quiet(0)"},
		{"injected-api", "/list", "322 #Go 3 IRC (tools): Go", "322 &quiet 0"},
	} {
		t.Run(tc.backend, func(t *testing.T) {
			m, n, stub := relayNetwork(t)
			m.Lock()
			defer m.Unlock()
			n.Profile.Backend = tc.backend
			if _, err := n.ChannelBrowserNetwork(); err == nil {
				t.Fatal("relay core accepted as an IRC network")
			}
			server := func(id relay.ID, name string) {
				b := relay.Buffer{ID: id, Name: "irc.server." + name, Local: map[string]string{"type": "server", "plugin": "irc", "server": name}}
				n.relayResponse(relay.Response{Type: "buffer", Event: "buffer_opened", BufferID: id, Body: body(t, b)})
			}
			server(4, "one")
			g, err := n.ChannelBrowserNetwork()
			if err != nil || g.Parent != n {
				t.Fatalf("account resolution: %v", err)
			}
			server(5, "two")
			if _, err := n.ChannelBrowserNetwork(); err == nil {
				t.Fatal("ambiguous request")
			}
			list := g.BeginList()
			if err := g.Client.List(); err != nil {
				t.Fatal(err)
			}
			var seq relay.ID
			send := func(id relay.ID, tag, text string) {
				seq++
				line := relay.Line{ID: seq, Displayed: true, Tags: []string{tag, "irc_numeric"}, Message: text}
				n.relayResponse(relay.Response{Type: "line", BufferID: id, Event: "buffer_line_added", Body: body(t, line)})
			}
			send(4, "irc_321", "Channel Users")
			send(4, "irc_privmsg", tc.row)
			send(5, "irc_322", tc.row)
			send(5, "irc_323", "end")
			if len(list.Entries) != 0 || !list.Loading {
				t.Fatal("unrelated line changed list")
			}
			before := entries(g, "Server")
			send(4, "irc_322", tc.row)
			send(4, "irc_322", tc.empty)
			send(4, "irc_323", "end")
			if list.Loading || len(list.Entries) != 2 || list.Entries[g.Fold("#go")] != (ListedChannel{"#Go", "IRC (tools): Go", 3}) || list.Entries[g.Fold("&quiet")].Name != "&quiet" {
				t.Fatalf("list %+v", list)
			}
			if entries(g, "Server") != before {
				t.Fatal("LIST flooded server buffer")
			}
			if err := g.Client.Join("#Go"); err != nil {
				t.Fatal(err)
			}
			if got := stub.sent(); got != "4:"+tc.command+"|4:/join #Go" {
				t.Fatalf("commands %q", got)
			}
			send(4, "irc_323", "native list")
			if !strings.Contains(entries(g, "Server"), "native list") {
				t.Fatal("swallowed native /list output")
			}
		})
	}
}

func TestChannelListIRC(t *testing.T) {
	for _, kind := range []string{"", "soju", "znc"} {
		t.Run("IRC"+kind, func(t *testing.T) {
			m := NewManager()
			n := m.Add(core.Profile{ID: "test", Bouncer: kind})
			if kind != "" {
				n.IRC = &irc.Client{}
				child := m.Add(core.Profile{ID: "child", Bouncer: kind, NetworkID: "upstream"})
				child.Parent, child.Ready, child.Client = n, true, &irc.Client{}
			}
			g, err := n.ChannelBrowserNetwork()
			if err != nil || (kind != "" && g.Parent != n) {
				t.Fatalf("wrong network %v", err)
			}
			l := g.BeginList()
			for _, line := range []string{":irc 321 me Channel :Users", ":irc 322 me #a 2 :small room", ":irc 322 me #b 0", ":irc 322 me #a,#b 3 :invalid", ":irc 322 me * 1 :private", ":irc 323 me :end"} {
				g.handleIRC(g.Gen, irc.Event{Message: mustParse(t, line)})
			}
			if l.Loading || len(l.Entries) != 2 || l.Entries["#a"].Topic != "small room" || l.Entries["#b"].Name != "#b" {
				t.Fatalf("%+v", l)
			}
			l = g.BeginList()
			g.listMessage(mustParse(t, ":irc 263 me WHO :busy"))
			if !l.Loading {
				t.Fatal("unrelated throttle")
			}
			g.listMessage(mustParse(t, ":irc 263 me LIST :busy"))
			if l.Loading || l.Error == "" {
				t.Fatal("no throttle error")
			}
			l = g.BeginList()
			l.Expire(time.Now().Add(time.Minute))
			if l.Loading || l.Error == "" {
				t.Fatal("stalled request")
			}
		})
	}
}

func TestLiveChannelBrowser(t *testing.T) {
	addr := os.Getenv("IRKKI_LIST_FIXTURE")
	if addr == "" {
		t.Skip("run scripts/test-weechat.py for the disposable relay")
	}
	m := NewManager()
	defer m.Shutdown()
	m.Lock()
	parent := m.Connect(core.Profile{ID: "test", Name: "fixture", Backend: "weechat", Address: "ws://" + addr + "/api", DisableTLS: true}, "testpass", "")
	m.Unlock()
	deadline := time.Now().Add(12 * time.Second)
	var list *ChannelList
	for time.Now().Before(deadline) {
		m.Lock()
		if list == nil {
			if child, err := parent.ChannelBrowserNetwork(); err == nil {
				list = child.BeginList()
				client := child.Client
				m.Unlock()
				if err := client.List(); err != nil {
					t.Fatal(err)
				}
				continue
			}
		} else if !list.Loading {
			defer m.Unlock()
			if list.Error != "" || len(list.Entries) != 2 || list.Entries["#tiny"] != (ListedChannel{"#tiny", "Small channel", 3}) || list.Entries["#empty"].Name != "#empty" {
				t.Fatalf("LIST result %+v", list)
			}
			return
		}
		m.Unlock()
		time.Sleep(25 * time.Millisecond)
	}
	m.Lock()
	defer m.Unlock()
	t.Fatalf("no complete channel list, status %s, list %+v", parent.Status, list)
}

func TestChannelListWeeChatWithoutServerBuffer(t *testing.T) {
	m, n, stub := relayNetwork(t)
	m.Lock()
	defer m.Unlock()
	b := relay.Buffer{ID: 7, Name: "irc.test.#go", ShortName: "#go", Local: map[string]string{"server": "test", "type": "channel", "plugin": "irc"}}
	n.relayResponse(relay.Response{Type: "buffers", Body: body(t, []relay.Buffer{b})})
	child, err := n.ChannelBrowserNetwork()
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Client.List(); err != nil {
		t.Fatal(err)
	}
	if err := child.Client.Join("#new"); err != nil {
		t.Fatal(err)
	}
	if got := stub.sent(); got != "7:/list -raw *|7:/join #new" {
		t.Fatal(got)
	}
}
