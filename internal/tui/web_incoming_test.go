//go:build !noweb

package tui

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/relayapi"
	"github.com/rnocx/irkki/internal/web"
	"github.com/rnocx/irkki/internal/webbridge"
)

func TestRelayIncomingAndReplies(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	var mu sync.Mutex
	var conn net.Conn
	say := func(line string) {
		mu.Lock()
		defer mu.Unlock()
		fmt.Fprint(conn, line+"\r\n")
	}
	go func() {
		c, err := listener.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		mu.Lock()
		conn = c
		mu.Unlock()
		scan := bufio.NewScanner(c)
		for scan.Scan() {
			switch line := scan.Text(); {
			case strings.HasPrefix(line, "CAP LS"):
				say(":s CAP * LS :")
			case strings.HasPrefix(line, "USER "):
				say(":s 001 me :Welcome")
			case line == "JOIN #go":
				say(":me JOIN #go")
				say(":s 353 me = #go :@me ann")
				say(":s 366 me #go :end")
			case strings.HasPrefix(line, "PRIVMSG NickServ "):
				say(":NickServ!s@services NOTICE me :You are now identified")
			case strings.HasPrefix(line, "MODE #go"):
				say(":s 482 me #go :You're not channel operator")
			}
		}
	}()
	a := newApp()
	runSim(t, a)
	a.ui.QueueUpdateDraw(func() {
		a.connect(core.Profile{ID: "in", Name: "Local", Address: listener.Addr().String(), Nick: "me", DisableTLS: true, Channels: []string{"#go"}}, "", "")
	})
	var n *network
	waitSim(t, a, func() bool { n = a.networks[0]; return n.status == "connected" && n.state.Roster.Has("#go") })
	say(":old!u@h PRIVMSG me :said before the relay started")
	say(":quiet!u@h PRIVMSG me :nothing new here")
	waitSim(t, a, func() bool { return len(n.state.Buffer("quiet").Entries) == 1 })
	var native, browser *webView
	a.ui.QueueUpdateDraw(func() {
		a.nativeView = a.newWebView()
		native = a.nativeView
		native.chats, native.status = true, true
		a.startWebView()
		browser = a.web
	})
	private := func(v *webView, name string) (lines []string) {
		a.ui.QueueUpdateDraw(a.render)
		a.ui.QueueUpdate(func() {
			for _, row := range v.previous {
				for _, b := range row.Buffers {
					if b.Private && b.Label == name {
						for _, l := range b.Lines {
							lines = append(lines, l.Text)
						}
					}
				}
			}
		})
		return lines
	}
	say(":s 372 me :- message of the day")
	say(":old!u@h PRIVMSG me :a new message")
	say(":fresh!u@h PRIVMSG me :first contact")
	say(":NickServ!s@services NOTICE me :register please")
	waitSim(t, a, func() bool { return len(n.state.Buffer("fresh").Entries) == 1 })
	if got := private(native, "old"); len(got) != 2 || got[0] != "<old> said before the relay started" {
		t.Fatal("existing chat", got)
	}
	if got := private(native, "fresh"); len(got) != 1 {
		t.Fatal("new chat", got)
	}
	if got := private(native, "quiet"); len(got) != 1 {
		t.Fatal("earlier chat", got)
	}
	// A service's notices are shared. What the host typed to it is not.
	a.ui.QueueUpdateDraw(func() {
		n.state.Buffer("NickServ").Add(core.Entry{Text: "<me> hostsecret", At: time.Now()})
	})
	if got := private(native, "NickServ"); len(got) != 1 || got[0] != "<NickServ> register please" {
		t.Fatal("service chat", got)
	}
	if got := private(browser, "fresh"); got != nil {
		t.Fatal("browser saw a direct message", got)
	}
	var m webbridge.Action
	waitSim(t, a, func() bool {
		for _, row := range native.previous {
			for _, b := range row.Buffers {
				if b.Label == "#go" && b.Target != 0 {
					m = webbridge.Action{Network: row.ID, Buffer: b.ID, Target: b.Target}
					return true
				}
			}
		}
		return false
	})
	for _, tc := range []struct{ kind, name, args, want string }{
		{"service", "NickServ", "IDENTIFY secret", "You are now identified"},
		{"mode", "", "+m", "not channel operator"},
	} {
		q := m
		q.Kind, q.Name, q.Args = tc.kind, tc.name, tc.args
		lines, err := native.ActReplies(t.Context(), q)
		if err != nil || !slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, tc.want) }) {
			t.Fatal(tc.kind, lines, err)
		}
	}
	relayServer, err := relayapi.Start(relayapi.Config{Address: "127.0.0.1:0", Queries: true, Access: relayapi.Access{Moderate: true}, Verify: func(string) bool { return true }}, native)
	if err != nil {
		t.Fatal(err)
	}
	defer relayServer.Stop()
	guest := newApp()
	runSim(t, guest)
	guest.ui.QueueUpdateDraw(func() {
		guest.connect(core.Profile{ID: "remote:home", Backend: "irkki", Name: "home", Address: relayServer.URL}, "relay test password", "")
	})
	var remote *network
	var channel string
	waitSim(t, guest, func() bool {
		for _, n := range guest.networks {
			for key := range n.remote {
				if n.profile.Backend == "irkki" && n.metadata[key].Local["type"] == "channel" {
					remote, channel = n, key
					return true
				}
			}
		}
		return false
	})
	for _, tc := range []struct{ input, want string }{
		{"/msg NickServ IDENTIFY guestsecret", "You are now identified"},
		{"/mode +m", "not channel operator"},
	} {
		guest.ui.QueueUpdateDraw(func() {
			guest.selectBuffer(selection{remote, channel})
			guest.input.SetText(tc.input)
			guest.input.done(tcell.KeyEnter)
			if guest.input.GetText() != "" {
				t.Error("input held for the reply")
			}
		})
		// Longer than waitSim allows, because the host collects replies first.
		for deadline, got := time.Now().Add(10*time.Second), false; !got; time.Sleep(50 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatal("no reply to", tc.input)
			}
			guest.ui.QueueUpdate(func() {
				got = slices.ContainsFunc(guest.consoleNet.state.Buffer(consoleName).Entries, func(e core.Entry) bool { return strings.Contains(e.Text, tc.want) })
			})
		}
	}

	// The network's row opens a status buffer that takes commands.
	var status string
	waitSim(t, guest, func() bool {
		for name := range remote.metadata {
			if name != "Server" && remote.isRelayStatus(name) {
				status = name
			}
		}
		return status != ""
	})
	own := status
	holds := func(text string) (found bool) {
		guest.ui.QueueUpdate(func() {
			found = slices.ContainsFunc(remote.state.Buffer(own).Entries, func(e core.Entry) bool { return strings.Contains(e.Text, text) })
		})
		return found
	}
	// Server lines from before the guest connected, and live ones after.
	say(":s NOTICE me :a live server notice")
	waitSim(t, guest, func() bool {
		entries := remote.state.Buffer(own).Entries
		return slices.ContainsFunc(entries, func(e core.Entry) bool { return strings.Contains(e.Text, "a live server notice") })
	})
	for _, want := range []string{"Welcome", "message of the day"} {
		if !holds(want) {
			t.Error("server buffer is missing", want)
		}
	}
	for _, secret := range []string{"register please", "first contact"} {
		if holds(secret) {
			t.Error("server buffer shared", secret)
		}
	}
	// The guest's own reply lines outlast later windows from the host.
	guest.ui.QueueUpdate(func() { remote.state.Buffer(own).Append("[reply] kept") })
	say(":s NOTICE me :another notice")
	waitSim(t, guest, func() bool {
		entries := remote.state.Buffer(own).Entries
		return slices.ContainsFunc(entries, func(e core.Entry) bool { return strings.Contains(e.Text, "another notice") })
	})
	if !holds("[reply] kept") {
		t.Error("a new window erased a local reply")
	}
	enter := func(text string) (notice string) {
		guest.ui.QueueUpdateDraw(func() {
			group := bufferGroup{remote, remote.metadata[status].Local["server_id"]}
			if group.statusBuffer() != status {
				t.Error("network row doesn't open the status buffer")
			}
			guest.selectBuffer(selection{remote, status})
			guest.input.SetText(text)
			guest.input.done(tcell.KeyEnter)
			notice = guest.status.GetText(true)
		})
		return notice
	}
	for text, want := range map[string]string{"hello": "select a channel", "/part": "name a channel", "/topic x": "needs a channel", "/mode +m": "name a target", "/invite ann bob": "use /invite", "/msg nobody hi": "isn't in a channel"} {
		if got := enter(text); !strings.Contains(got, want) {
			t.Error(text, got)
		}
	}
	enter("/mode #go +i")
	for deadline, got := time.Now().Add(10*time.Second), false; !got; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("no reply in the status buffer")
		}
		guest.ui.QueueUpdate(func() {
			// The server's own line arrives first. Wait for the reply, so that the
			// request is over before the next one.
			got = slices.ContainsFunc(remote.state.Buffer(status).Entries, func(e core.Entry) bool {
				return strings.HasPrefix(e.Text, "[reply] ") && strings.Contains(e.Text, "not channel operator")
			})
		})
	}
	enter("/msg ann from the status buffer")
	waitSim(t, a, func() bool {
		return slices.ContainsFunc(n.state.Buffer("ann").Entries, func(e core.Entry) bool { return strings.Contains(e.Text, "from the status buffer") })
	})
	// The remote's own row works too while the host shares one network. The
	// row is there while the Irkki window is hidden.
	guest.ui.QueueUpdateDraw(func() {
		guest.visual.HideIrkki = true
		guest.selectBuffer(selection{remote, "Server"})
		guest.input.SetText("/query ann")
		guest.input.done(tcell.KeyEnter)
	})
	waitSim(t, guest, func() bool { return remote.bufferLabel(guest.selected.name) == "ann" })
	guest.ui.QueueUpdateDraw(func() {
		guest.selectBuffer(selection{remote, "Server"})
		guest.input.SetText("/mode #go +t")
		guest.input.done(tcell.KeyEnter)
	})
	for deadline, got := time.Now().Add(10*time.Second), false; !got; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("no reply in the remote's own buffer")
		}
		guest.ui.QueueUpdate(func() {
			got = slices.ContainsFunc(remote.state.Buffer("Server").Entries, func(e core.Entry) bool { return strings.Contains(e.Text, "not channel operator") })
		})
	}
	// With several networks, the remote's row can't tell which one is meant.
	guest.ui.QueueUpdate(func() {
		other := remote.metadata[channel]
		other.Name, other.ID = "other", 999
		other.Local = map[string]string{"type": "channel", "server": "B", "server_id": "9.0", "channel": "#b"}
		remote.state.Buffer("other")
		remote.metadata["other"], remote.remote["other"] = other, 999
		remote.remoteWindows[999] = remoteWindow{writable: true}
		if _, err := remote.statusRoute("Server", "/join #x"); err == nil || !strings.Contains(err.Error(), "several networks") {
			t.Error("ambiguous network", err)
		}
		if _, err := remote.statusRoute(own, "/join #x"); err != nil {
			t.Error("network row", err)
		}
	})

	// The password must not be echoed into a host buffer.
	a.ui.QueueUpdate(func() {
		for _, b := range n.state.Buffers {
			for _, e := range b.Entries {
				if strings.Contains(e.Text, "IDENTIFY") {
					t.Error("password echoed in", b.Name)
				}
			}
		}
	})
}

func TestRelayGuestAlerts(t *testing.T) {
	a := newApp()
	n := &network{profile: core.Profile{Backend: "irkki", ID: "remote:x", Name: "x"}, state: core.NewState("me"), status: "connected",
		remote: map[string]relay.ID{}, ids: map[relay.ID]string{}, groups: map[string]relay.Group{}}
	a.networks = []*network{n}
	a.selected = selection{n, "Server"}
	a.visual.Notify = "bell"
	deliver := func(lines ...relayapi.Line) bool {
		n.lastAlert = time.Time{}
		data, _ := json.Marshal(relayapi.Delivery{State: relayapi.State{Epoch: "e", Buffers: []relayapi.Buffer{{Network: 1, ID: 2, Target: 3, Name: "ann", Private: true, Lines: lines}}}})
		a.irkkiState(n, data)
		return !n.lastAlert.IsZero()
	}
	old := relayapi.Line{Cursor: 1, At: time.Now(), Text: "<ann> old", Highlight: true}
	if deliver(old) {
		t.Fatal("alerted for the first snapshot")
	}
	if deliver(old) {
		t.Fatal("alerted twice")
	}
	loaded := relayapi.Line{Cursor: 2, At: time.Now(), Text: "<ann> history", Highlight: true, Playback: true}
	if deliver(old, loaded) {
		t.Fatal("alerted for history")
	}
	if !deliver(old, loaded, relayapi.Line{Cursor: 3, At: time.Now(), Text: "<ann> now", Highlight: true}) {
		t.Fatal("no alert for a new message")
	}
	// A channel or chat the host shares late brings old lines with new cursors.
	for i, private := range []bool{false, true} {
		n.lastAlert = time.Time{}
		late := relayapi.Line{Cursor: uint64(10 + i), At: time.Now().Add(-time.Hour), Text: "<bob> me: earlier", Highlight: true}
		data, _ := json.Marshal(relayapi.Delivery{State: relayapi.State{Epoch: "e", Buffers: []relayapi.Buffer{{Network: 1, ID: uint64(20 + i), Target: 3, Name: fmt.Sprint("late", i), Private: private, Lines: []relayapi.Line{late}}}}})
		a.irkkiState(n, data)
		if !n.lastAlert.IsZero() {
			t.Fatal("alerted for an old line", private)
		}
	}
}

func TestRelayAutostart(t *testing.T) {
	dir := t.TempDir()
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(key, dir)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	if err := core.SaveConfig(core.Config{RelayListener: []string{"api", fmt.Sprint(port)}, RelayAutostart: true}); err != nil {
		t.Fatal(err)
	}
	a, vault := vaultApp(t)
	verifier, err := web.NewPassword("temporary password")
	if err != nil || vault.Create("vault fixture") != nil || vault.Set(relayPasswordKey, verifier) != nil {
		t.Fatal("fixture", err)
	}
	a.persist = true
	runSim(t, a)
	a.ui.QueueUpdateDraw(a.autostartRelay)
	waitSim(t, a, func() bool { return a.native.server.Running() })
	a.ui.QueueUpdateDraw(func() {
		a.relayCommand([]string{"stop"})
		a.autostartRelay() // as after a later vault unlock
		if a.native.starting || a.native.server.Running() {
			t.Error("autostart undid a manual stop")
		}
		a.relayCommand([]string{"remove"})
	})
	waitSim(t, a, func() bool { return !a.native.saving })
	cfg, err := core.LoadConfig()
	if _, stored := vault.Get(relayPasswordKey); stored == nil || err != nil && !core.MissingProfiles(err) || len(cfg.RelayListener) != 0 || cfg.RelayAutostart || a.native.config.Address != "" {
		t.Fatal("relay not removed", cfg.RelayListener, cfg.RelayAutostart, stored, err)
	}
}

func TestRelayIncomingGrouped(t *testing.T) {
	for _, backend := range []string{"injected-api", "weechat"} {
		t.Run(backend, func(t *testing.T) {
			a, n := workflowFixture(t)
			n.profile.Backend = backend
			n.relay = &webRelay{allowed: true, sent: make(chan string, 1)}
			n.status = "connected"
			n.remote = map[string]relay.ID{}
			n.ids = map[relay.ID]string{}
			dm := func(id relay.ID, peer string) string {
				a.relayBuffer(n, relay.Buffer{ID: id, Name: "irc.net." + peer, Local: map[string]string{"type": "private", "plugin": "irc", "server": "net", "nick": "me", "channel": peer}})
				return "irc.net." + peer
			}
			add := func(name, id, text string, live bool) {
				author, _, _ := strings.Cut(strings.TrimPrefix(text, "<"), ">")
				if author == "me" {
					author = ""
				}
				n.state.Buffer(name).Add(core.Entry{ID: id, Text: text, Live: live, Author: author})
			}
			ann, serv := dm(9, "ann"), dm(10, "NickServ")
			add(ann, "relay:1", "<ann> before", false)
			add(serv, "relay:4", "<NickServ> identify", true)
			add(serv, "relay:7", "<me> hostsecret", true)
			v := a.newWebView()
			a.nativeView, v.chats = v, true
			private := func() (lines []webbridge.Line) {
				v.publish()
				for _, row := range v.previous {
					for _, b := range row.Buffers {
						if b.Private {
							lines = append(lines, b.Lines...)
						}
					}
				}
				return lines
			}
			old := private()
			if len(old) != 2 || old[0].Text != "<ann> before" || old[1].Text != "<NickServ> identify" || !old[0].Playback || old[0].Cursor == 0 {
				t.Fatal("history", old)
			}
			add(ann, "relay:5", "<ann> hello", true)
			add(ann, "relay:6", "<me> mine", true)
			got := private()
			if len(got) != 4 || got[0].Cursor != old[0].Cursor || got[1].Playback || !got[1].Highlight || got[2].Highlight {
				t.Fatal(got)
			}
		})
	}
}
