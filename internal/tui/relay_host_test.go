//go:build !noweb

package tui

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/relayapi"
	"github.com/rnocx/irkki/internal/webbridge"
)

func TestIrkkiRelayTerminals(t *testing.T) {
	t.Run("default", func(t *testing.T) { testRelayTerminals(t, false, false) })
	t.Run("host-reports", func(t *testing.T) { testRelayTerminals(t, false, true) })
	t.Run("queries-and-reads", func(t *testing.T) { testRelayTerminals(t, true, false) })
}
func testRelayTerminals(t *testing.T, shared, reports bool) {
	dir := t.TempDir()
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(key, dir)
	}
	host, hv := vaultApp(t)
	guest, gv := vaultApp(t)
	if hv.Create("host vault") != nil || gv.Create("guest vault") != nil {
		t.Fatal("fixture credential stores")
	}
	upstream := &webRelay{allowed: true, sent: make(chan string, 2)}
	const channel = "irc.network.#go"
	n := &network{profile: core.Profile{ID: "test", Name: "Libera", Backend: "weechat"}, state: core.NewState("me"), status: "connected", relay: upstream,
		remote: map[string]relay.ID{channel: 8}, ids: map[relay.ID]string{8: channel}}
	n.rememberMetadata(relay.Buffer{Name: channel, ID: 8, Local: map[string]string{"type": "channel", "plugin": "irc", "server": "network", "nick": "me", "channel": "#go"}})
	n.state.Buffer(channel).Append("<ann> first")
	n.state.Roster.ReplaceMembers(channel, []irc.Member{{Nick: "me", Prefix: "@"}, {Nick: "ann"}})
	host.networks = []*network{n}
	host.selected = selection{n, "Server"}
	runSim(t, host)
	runSim(t, guest)
	send := func(a *app, text string) {
		a.ui.QueueUpdateDraw(func() { a.input.SetText(text); a.input.done(tcell.KeyEnter) })
	}
	save := func(a *app, count int) {
		a.ui.QueueUpdateDraw(func() {
			form := a.frontForm()
			if form == nil {
				t.Error("missing password prompt", a.statusBase)
				return
			}
			for i := range count {
				form.GetFormItem(i).(*tview.InputField).SetText("temporary password")
			}
			pressButton(form, "Save")
		})
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	options := " -chat-only"
	if reports {
		options = "" // commands, which the reports need
	}
	if shared {
		options = " -sync-reads -all -network=test -server=network"
	}
	send(host, fmt.Sprintf("/relay add api %d%s", port, options))
	send(host, "/relay password")
	save(host, 2)
	waitSim(t, host, func() bool { return !host.native.saving })
	// Forget the in-memory listener to exercise the restart path.
	host.ui.QueueUpdate(func() { host.native = relayControl{} })
	send(host, "/relay list")
	host.ui.QueueUpdate(func() {
		if !strings.Contains(consoleText(host), fmt.Sprint(port)) || host.native.server.Running() {
			t.Error(consoleText(host))
		}
	})
	send(host, "/relay start")
	waitSim(t, host, func() bool { return host.native.server.Running() })
	send(host, "/web stop")
	send(guest, fmt.Sprintf("/remote add home http://127.0.0.1:%d", port))
	save(guest, 1)
	waitSim(t, guest, func() bool { return strings.Contains(guest.statusBase, "Remote saved") })
	send(guest, "/remote autoconnect home on")
	send(guest, "/remote list")
	guest.ui.QueueUpdate(func() {
		if !strings.Contains(consoleText(guest), "home (auto)") || len(guest.profiles) != 0 {
			t.Error(consoleText(guest))
		}
		guest.persist = true
		guest.remoteGeneration = nil // simulate a fresh process
		guest.startRemotes()
		guest.persist = false
	})
	var remote *network
	var name string
	waitSim(t, guest, func() bool {
		for _, candidate := range guest.networks {
			if candidate.profile.Backend == "irkki" && candidate.status == "connected" {
				for key := range candidate.remote {
					if candidate.bufferLabel(key) == "#go" {
						remote, name = candidate, key
						return true
					}
				}
			}
		}
		return false
	})
	guest.ui.QueueUpdateDraw(func() {
		b := remote.state.Buffer(name)
		if len(b.Entries) != 1 || b.Entries[0].Text != "<ann> first" {
			t.Error("initial snapshot", b.Entries)
		}
		guest.selectBuffer(selection{remote, name})
	})
	if reports {
		// The guest reads and pins the certificate the host sees.
		testGuestCertificate(t, host, guest, remote, send)
		// Every report the host offers, and what the guest must not learn from it.
		for _, report := range [][2]string{{"status", "Running since"}, {"clients", "this connection"}, {"logins", "127.0.0.1"}, {"list", "Guests can"}} {
			send(guest, "/remote run home "+report[0])
			waitSim(t, guest, func() bool { return strings.Contains(consoleText(guest), report[1]) && !remote.hostBusy })
		}
		guest.ui.QueueUpdate(func() {
			got := consoleText(guest)
			if strings.Contains(got, "temporary password") || !strings.Contains(got, "> /remote run home list") || strings.Contains(got, "/relay disconnect") {
				t.Error(got)
			}
		})
		// The host's window is a buffer of the remote, and typing there asks
		// the host without touching this computer's relay.
		var window string
		waitSim(t, guest, func() bool {
			for key := range remote.metadata {
				if remote.isHostWindow(key) {
					window = key
				}
			}
			return window != "" && strings.Contains(entryText(remote.state.Buffer(window)), "> /relay add")
		})
		guest.ui.QueueUpdateDraw(func() {
			guest.selectBuffer(selection{remote, window})
			if label := remote.bufferLabel(window); label != "Irkki @ home" {
				t.Error("label", label)
			}
		})
		send(guest, "/relay stop")
		send(guest, "hello host")
		send(guest, "/relay logins")
		waitSim(t, guest, func() bool {
			return strings.Contains(entryText(remote.state.Buffer(window)), "Host relay sign-ins") && !remote.hostBusy
		})
		host.ui.QueueUpdateDraw(func() {
			if !host.native.server.Running() {
				t.Error("the guest stopped the host's relay")
			}
			host.report("after logins")
		})
		waitSim(t, guest, func() bool {
			text := entryText(remote.state.Buffer(window))
			return strings.Contains(text, "after logins") && strings.Contains(text, "> /relay logins")
		})
		guest.ui.QueueUpdate(func() {
			if strings.Contains(entryText(remote.state.Buffer(window)), "temporary password") || strings.Contains(consoleText(guest), "> /relay stop") {
				t.Error(entryText(remote.state.Buffer(window)))
			}
		})
		// The host's networks, from the guest. /connect and /disconnect in the
		// window never act on the guest's own.
		address, _ := silentServer(t)
		host.ui.QueueUpdate(func() {
			host.profiles = append(host.profiles, core.Profile{ID: "secret-id", Name: "Plain", Nick: "me", Address: address, DisableTLS: true})
		})
		ask := func(line, answer string) {
			t.Helper()
			send(guest, line)
			waitSim(t, guest, func() bool {
				return strings.Contains(entryText(remote.state.Buffer(window)), answer) && !remote.hostBusy
			})
		}
		ask("/networks", "Plain                disconnected")
		ask("/disconnect Libera", "Do Libera on the host")
		ask("/connect libera", "Libera is already connected")
		ask("/connect plain", "Connecting to Plain")
		ask("/disconnect Plain", "Disconnected Plain")
		ask("/reconnect nowhere", "nowhere isn't one of the host's networks")
		send(guest, "/disconnect")
		send(guest, "/connect")
		send(guest, "/irkki disconnect")
		// The host's own note arrives with its next update.
		waitSim(t, guest, func() bool {
			return strings.Contains(entryText(remote.state.Buffer(window)), "A relay guest asked to disconnect Plain")
		})
		guest.ui.QueueUpdate(func() {
			if remote.status != "connected" || guest.frontForm() != nil {
				t.Error("acted on the guest", remote.status, guest.statusBase)
			}
			text := entryText(remote.state.Buffer(window))
			if strings.Contains(text, "secret-id") || strings.Contains(text, address) {
				t.Error(text)
			}
		})
		// A network that wasn't open shows up on the guest, ready for /join.
		irc := welcomingServer(t)
		host.ui.QueueUpdate(func() {
			host.profiles = append(host.profiles, core.Profile{ID: "new-id", Name: "Fresh", Nick: "me", Address: irc, DisableTLS: true})
		})
		ask("/connect Fresh", "Connecting to Fresh")
		var server string
		waitSim(t, guest, func() bool {
			for key, meta := range remote.metadata {
				if meta.Local["server"] == "Fresh" && meta.Local["type"] == "server" && remote.state.Buffer(key).Topic == "" {
					server = key
				}
			}
			return server != ""
		})
		send(guest, "/join Fresh")
		guest.ui.QueueUpdate(func() {
			if !strings.Contains(guest.statusBase, "Here: /relay") {
				t.Error(guest.statusBase)
			}
		})
		guest.ui.QueueUpdateDraw(func() {
			guest.input.SetText("")
			guest.selectBuffer(selection{remote, server})
		})
		// The host's WeeChat server "network" must not be taken for a saved
		// network of the same name.
		namesake, _ := silentServer(t)
		host.ui.QueueUpdate(func() {
			host.profiles = append(host.profiles, core.Profile{ID: "namesake", Name: "network", Nick: "me", Address: namesake, DisableTLS: true})
		})
		guest.ui.QueueUpdate(func() {
			for key, meta := range remote.metadata {
				if meta.Local["server"] == "network" && meta.Local["type"] == "server" {
					if guest.joinThroughHost(remote, key, []string{"/join", "#wrong"}, "no channel") {
						t.Error("took a server inside another connection")
					}
				}
			}
		})
		send(guest, "/join #x")
		waitSim(t, guest, func() bool {
			for _, meta := range remote.metadata {
				if meta.Local["server"] == "Fresh" && meta.Local["channel"] == "#x" {
					return true
				}
			}
			return false
		})
		guest.ui.QueueUpdateDraw(func() { guest.selectBuffer(selection{remote, window}) })
		send(guest, "/remote run home networks")
		waitSim(t, guest, func() bool { return strings.Contains(consoleText(guest), "home · Host networks") && !remote.hostBusy })
		// Merged, the host's lines are in the guest's own window and Ctrl+T
		// types to the host, over the real connection.
		press := func(key tcell.Key) {
			guest.ui.QueueUpdateDraw(func() {
				if e := guest.ui.GetInputCapture()(tcell.NewEventKey(key, 0, tcell.ModCtrl)); e != nil {
					t.Error("key passed through")
				}
			})
		}
		guest.ui.QueueUpdateDraw(func() {
			guest.visual.MergeIrkki = true
			guest.input.SetText("")
			guest.selectBuffer(guest.consoleSelection())
		})
		press(tcell.KeyCtrlT)
		send(guest, "/relay status")
		waitSim(t, guest, func() bool {
			text := guest.chat.GetText(true)
			return strings.Contains(text, "home  > /relay status") && strings.Contains(text, "home  home · Host status") && !remote.hostBusy
		})
		guest.ui.QueueUpdateDraw(func() {
			guest.input.SetText("/relay stop")
			guest.lost(remote, remote.generation, errors.New("link dropped"))
		})
		send(guest, "/relay stop")
		guest.ui.QueueUpdate(func() {
			if guest.relayAutoDone || guest.inputTarget() != nil || !strings.HasPrefix(guest.statusBase, "This line is in the Irkki window") {
				t.Error("ran on the guest after the drop", guest.statusBase)
			}
		})
		waitSim(t, guest, func() bool { return remote.status == "connected" && remote.hostWindowName() != "" })
		guest.ui.QueueUpdateDraw(func() {
			guest.visual.MergeIrkki = false
			guest.chatCache = nil
			guest.input.SetText("")
			guest.selectBuffer(selection{remote, remote.hostWindowName()})
		})
		// Disconnecting and connecting again from a chat stays in the chat, and
		// a chat of a remote that was let go takes it off the list.
		var chat string
		waitSim(t, guest, func() bool {
			for name := range remote.remote {
				if meta := remote.metadata[name]; meta.Local["type"] == "channel" {
					chat = name
				}
			}
			return chat != ""
		})
		guest.ui.QueueUpdateDraw(func() { guest.selectBuffer(selection{remote, chat}) })
		send(guest, "/remote disconnect home")
		waitSim(t, guest, func() bool { return remote.status == "disconnected" && guest.selected.name == chat })
		// Elsewhere, with a line waiting in the Irkki window, connecting leaves
		// the user where they are.
		guest.ui.QueueUpdateDraw(func() {
			guest.selectBuffer(guest.consoleSelection())
			guest.input.SetText("/relay stop")
			guest.selectBuffer(guest.mentionsSelection())
		})
		send(guest, "/remote connect home")
		waitSim(t, guest, func() bool { return remote.status == "connected" && remote.remote[chat] > 0 })
		guest.ui.QueueUpdate(func() {
			if !isMentions(guest.selected) {
				t.Error("moved while connecting", guest.selected.name)
			}
		})
		send(guest, "/remote disconnect home")
		waitSim(t, guest, func() bool { return remote.status == "disconnected" })
		guest.ui.QueueUpdateDraw(func() {
			guest.selectBuffer(guest.consoleSelection())
			guest.input.SetText("")
			guest.selectBuffer(selection{remote, chat})
		})
		send(guest, "/remote connect home")
		waitSim(t, guest, func() bool { return remote.status == "connected" && remote.remote[chat] > 0 })
		guest.ui.QueueUpdate(func() {
			if guest.selected != (selection{remote, chat}) {
				t.Error("left the chat on reconnect", guest.selected.name)
			}
		})
		// A reply for a chat that closed meanwhile makes no row of its own.
		guest.ui.QueueUpdateDraw(func() {
			before := len(remote.state.Buffers)
			guest.input.SetText("")
			guest.sendRelayInput(remote, chat, "/mode #go +m", false)
			delete(remote.metadata, chat)
			remote.state.Buffers = slices.DeleteFunc(remote.state.Buffers, func(b *core.Buffer) bool { return b.Name == chat })
			if len(remote.state.Buffers) != before-1 {
				t.Error("chat not removed")
			}
		})
		send(guest, "/remote disconnect home")
		waitSim(t, guest, func() bool { return remote.status == "disconnected" })
		send(guest, "/remote connect home")
		waitSim(t, guest, func() bool { return remote.status == "connected" && remote.remote[chat] > 0 })
		guest.ui.QueueUpdateDraw(func() { guest.selectBuffer(selection{remote, chat}) })
		send(guest, "/remote disconnect home")
		waitSim(t, guest, func() bool { return remote.status == "disconnected" })
		guest.ui.QueueUpdateDraw(func() {
			guest.closeBuffer()
			if slices.Contains(guest.networks, remote) {
				t.Error("still listed", guest.statusBase)
			}
		})
		send(guest, "/remote connect home")
		waitSim(t, guest, func() bool {
			for _, n := range guest.networks {
				if n.profile.Backend == "irkki" && n.status == "connected" && n.hostWindowName() != "" {
					remote = n
					return true
				}
			}
			return false
		})
		testGuestServers(t, host, guest, hv)
		var browser webbridge.HostReporter
		host.ui.QueueUpdate(func() { browser = host.startWebView().(webbridge.HostReporter) })
		if _, err := browser.HostList(t.Context()); err == nil {
			t.Error("the browser's view listed the relay")
		}
		var reporter webbridge.HostReporter
		host.ui.QueueUpdate(func() {
			host.native.config.Networks = []string{"test"}
			reporter = host.startWebView().(webbridge.HostReporter)
			host.nativeView = reporter.(*webView)
		})
		rows, err := reporter.HostList(t.Context())
		if got := strings.Join(rows, "\n"); err != nil || !strings.Contains(got, "Libera") || strings.Contains(got, "test") {
			t.Error("filter names", err, got)
		}
		host.ui.QueueUpdate(func() { host.native.config.Networks = nil })
		guest.ui.QueueUpdateDraw(func() {
			guest.visual.HideIrkki = true
			guest.selectBuffer(selection{remote, "Server"})
		})
		send(guest, "/remote run home status")
		waitSim(t, guest, func() bool { return strings.Contains(guest.statusBase, "Running since") && !remote.hostBusy })
		// A real dropped link must not turn the window into an ordinary
		// buffer, in either layout or before the next snapshot.
		for _, classic := range []bool{true, false} {
			waitSim(t, guest, func() bool { return remote.status == "connected" && remote.metadata[window].Local["host"] == "1" })
			guest.ui.QueueUpdateDraw(func() {
				guest.setClassic(classic)
				guest.selectBuffer(selection{remote, window})
				guest.lost(remote, remote.generation, errors.New("link dropped"))
				if !classic {
					guest.restoreConnectionBuffers(remote)
					guest.selectBuffer(selection{remote, window})
				}
				for _, line := range []string{"/relay stop", "/web stop", "/relay remove"} {
					guest.input.SetText(line)
					guest.send(line)
					if guest.selected.name != window || guest.relayAutoDone || !strings.HasPrefix(guest.statusBase, "Run that on the host") || strings.Contains(consoleText(guest), "> "+line) {
						t.Error(classic, line, "ran on the guest", guest.selected.name, guest.statusBase)
					}
				}
				if !classic {
					remote.offlineBuffers = nil
				}
			})
		}
		return
	}
	host.ui.QueueUpdateDraw(func() { n.state.Buffer(channel).Append("<ann> second"); host.render() })
	waitSim(t, guest, func() bool { return len(remote.state.Buffer(name).Entries) == 2 })
	send(guest, "hello")
	select {
	case msg := <-upstream.sent:
		if msg != "8:hello" {
			t.Fatal(msg)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("guest send failed")
	}
	expect := func(want string) {
		t.Helper()
		select {
		case got := <-upstream.sent:
			if got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		case <-time.After(4 * time.Second):
			guest.ui.QueueUpdate(func() { t.Errorf("missing %s, status %s", want, guest.statusBase) })
			t.FailNow()
		}
	}
	send(guest, "/me waves")
	expect("8:/me waves")
	send(guest, "/remote status home")
	guest.ui.QueueUpdate(func() {
		if strings.Contains(guest.statusBase, "whois") != shared || !strings.Contains(guest.statusBase, "HTTP (unencrypted)") {
			t.Error(guest.statusBase)
		}
		options := nicknameChoices(guest.selected, "ann")
		for _, option := range []string{"WHOIS", "Query", "Voice"} {
			if slices.Contains(options, option) != shared {
				t.Errorf("menu %v for shared=%v", options, shared)
			}
		}
	})
	if shared {
		for _, input := range []string{"/join #new", "/part", "/nick newNick", "/topic welcome here"} {
			send(guest, input)
			expect("8:" + input)
		}
		send(guest, "/topic -")
		expect("8:/topic -delete")
		for input, want := range map[string]string{
			"/join #new key":     "/join #new key",
			"/part #go see you":  "/part #go see you",
			"/away lunch":        "/away lunch",
			"/invite bob":        "/invite bob #go",
			"/mode +m":           "/mode #go +m",
			"/notice ann hi":     "/notice ann hi",
			"/ban *!*@bad":       "/mode #go +b *!*@bad",
			"/ctcp ann version":  "/ctcp ann VERSION",
			"/kick ann too loud": "/kick #go ann too loud",
		} {
			send(guest, input)
			expect("8:" + want)
		}
		click := func(label string) {
			guest.ui.QueueUpdateDraw(func() {
				guest.showPanel(panelNick, "ann")
				guest.runNickAction(slices.Index(guest.chrome.panel.choices, label))
			})
		}
		click("Voice")
		expect("8:/mode #go +v ann")
		click("WHOIS")
		expect("8:/whois ann")
		host.ui.QueueUpdate(func() {
			host.nativeView.whoisRelay(n, "network", relay.Line{Displayed: true, Tags: []string{"irc_311"}, Message: "ann user@example"})
			host.nativeView.whoisRelay(n, "network", relay.Line{Displayed: true, Tags: []string{"irc_318"}, Message: "ann end"})
		})
		waitSim(t, guest, func() bool { return guest.frontForm() != nil })
		guest.ui.QueueUpdateDraw(guest.dismiss)
		waitSim(t, host, func() bool { return n.state.Buffer(channel).Unread == 0 })
		host.ui.QueueUpdate(func() { host.startWebView() })
		click("Query")
		select {
		case got := <-upstream.sent:
			if got != "8:/query ann" {
				t.Fatal(got)
			}
		case <-time.After(3 * time.Second):
			guest.ui.QueueUpdate(func() { t.Error("missing query", guest.statusBase) })
			t.FailNow()
		}
		peer := relay.Buffer{ID: 10, Name: "irc.network.ann", ShortName: "ann", Local: map[string]string{"type": "private", "plugin": "irc", "server": "network", "nick": "me", "channel": "ann"}}
		host.ui.QueueUpdateDraw(func() {
			host.relayBuffer(n, peer)
			n.state.Buffer(peer.Name).Add(core.Entry{ID: "prior", Text: "before approval", Live: true})
			host.render()
		})
		waitSim(t, guest, func() bool { return remote.metadata[guest.selected.name].Local["type"] == "private" })
		guest.ui.QueueUpdateDraw(func() { guest.selectBuffer(selection{remote, name}) })
		send(guest, "/msg ann private reply")
		expect("10:private reply")
		waitSim(t, guest, func() bool { return remote.metadata[guest.selected.name].Local["type"] == "private" })
		send(guest, "hello ann")
		select {
		case got := <-upstream.sent:
			if got != "10:hello ann" {
				t.Fatal(got)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("missing reply")
		}
		host.ui.QueueUpdateDraw(func() {
			b := n.state.Buffer(peer.Name)
			b.Add(core.Entry{ID: "old", Text: "late replay"})
			b.Add(core.Entry{ID: "new", Text: "live reply", Live: true})
			host.render()
			if host.web.private(n, b) || len(host.web.previous[0].Buffers) != 1 {
				t.Error("browser saw native query")
			}
		})
		waitSim(t, guest, func() bool {
			lines := remote.state.Buffer(guest.selected.name).Entries
			// The guest gets the whole chat, earlier lines included.
			return len(lines) > 1 && lines[len(lines)-1].Text == "live reply" && slices.ContainsFunc(lines, func(e core.Entry) bool { return e.Text == "late replay" })
		})
		host.ui.QueueUpdateDraw(func() {
			peer.Local["otr_encrypted"] = "true"
			n.rememberMetadata(peer)
			host.render()
		})
		waitSim(t, guest, func() bool { return len(remote.remote) == 1 && isConsole(guest.selected) })
		host.ui.QueueUpdate(func() { host.stopWebView() })
		guest.ui.QueueUpdateDraw(func() { guest.selectBuffer(selection{remote, name}) })
	}
	host.ui.QueueUpdate(func() {
		if host.selected.name != "Server" || !shared && n.state.Buffer(channel).Unread != 2 {
			t.Error("remote affected host selection or reads")
		}
	})
	// Exact duplicate lines straddle the live/history boundary. Channel
	// key changes must be filtered out before the history page is built.
	host.ui.QueueUpdateDraw(func() {
		at := time.Now()
		for range 210 {
			n.state.Buffer(channel).Add(core.Entry{At: at, Text: "<ann> duplicate"})
		}
		n.state.Buffer(channel).Add(core.Entry{At: at, Kind: core.EventMode, Text: "* ann sets mode +k hidden-secret"})
		host.render()
	})
	waitSim(t, guest, func() bool { return len(remote.state.Buffer(name).Entries) == 212 })
	// A fresh socket starts with a bounded 100-line window. Older lines
	// are still available through explicit paging after a reconnect.
	send(guest, "/remote disconnect home")
	send(guest, "/remote reconnect home")
	waitSim(t, guest, func() bool {
		return remote.status == "connected" && remote.remote[name] != 0 && len(remote.state.Buffer(name).Entries) == 100
	})
	guest.ui.QueueUpdateDraw(func() { guest.selectBuffer(selection{remote, name}) })
	send(guest, "/history")
	waitSim(t, guest, func() bool { return len(remote.state.Buffer(name).Entries) == 200 })
	host.ui.QueueUpdateDraw(func() { n.state.Buffer(channel).Append("<ann> latest"); host.render() })
	waitSim(t, guest, func() bool { return len(remote.state.Buffer(name).Entries) == 201 })
	guest.ui.QueueUpdateDraw(func() {
		guest.chat.ScrollTo(0, 0)
		guest.remoteScrollTop()
		guest.remoteScrollTop()
	})
	waitSim(t, guest, func() bool { return len(remote.state.Buffer(name).Entries) == 213 })
	guest.ui.QueueUpdate(func() {
		b := remote.state.Buffer(name)
		if b.Entries[0].Text != "<ann> first" || b.Entries[212].Text != "<ann> latest" || remote.remoteWindows[remote.remote[name]].more {
			t.Error("wrong history boundary")
		}
		seen := map[uint64]bool{}
		for _, e := range b.Entries {
			if e.RelayCursor == 0 || seen[e.RelayCursor] || strings.Contains(e.Text, "hidden-secret") {
				t.Error("invalid history entry", e)
				break
			}
			seen[e.RelayCursor] = true
		}
	})
	// Simulate a stalled reader whose last cursor has expired.
	host.ui.QueueUpdateDraw(func() {
		for range 1100 {
			n.state.Buffer(channel).Append("<ann> beyond retention")
		}
		host.render()
	})
	waitSim(t, guest, func() bool {
		lines := remote.state.Buffer("Server").Lines
		return slices.ContainsFunc(lines, func(line string) bool { return strings.Contains(line, "Relay gap in network / #go") })
	})
	send(guest, "/remote autoconnect home off")
	cfg, err := core.LoadConfig()
	if auto, ok := cfg.RemoteAutoconnect["home"]; err != nil || !ok || auto || len(cfg.Profiles) != 0 {
		t.Fatal("remote leaked into profiles or did not persist", err)
	}
	send(guest, "/remote disconnect home")
	send(guest, "/remote reconnect home")
	waitSim(t, guest, func() bool { return remote.status == "connected" && len(remote.remote) > 0 })
	// A line typed in the Irkki window, left and then erased, must not come
	// back when the remote goes.
	guest.ui.QueueUpdateDraw(func() {
		guest.visual.HideIrkki = false
		guest.render()
		guest.selectBuffer(guest.consoleSelection())
		guest.input.SetText("/relay stop")
		for name := range remote.remote {
			guest.selectBuffer(selection{remote, name})
			break
		}
		guest.selectBuffer(guest.consoleSelection())
		guest.input.SetText("")
		guest.input.done(tcell.KeyEnter)
		guest.send("/remote remove home")
		if slices.Contains(guest.networks, remote) || guest.input.GetText() != "" {
			t.Error("old line came back", guest.input.GetText())
		}
	})
	waitSim(t, guest, func() bool { return strings.Contains(guest.statusBase, "Removed remote") })
	cfg, err = core.LoadConfig()
	if err != nil || len(cfg.RemoteAutoconnect) != 0 {
		t.Fatal("remote index survived removal", err)
	}
	send(host, "/relay stop")
	host.ui.QueueUpdate(func() {
		if host.native.server != nil || host.web != nil || host.nativeView != nil {
			t.Error("relay did not release its view")
		}
	})
}

func TestRelayDefaultPermissions(t *testing.T) {
	for args, want := range map[string][4]bool{ // commands, moderate, queries, otr
		"api 9000":                  {true, true, true, false},
		"api 9000 -channel=#go":     {true, true, true, false},
		"api 9000 -sync-reads":      {true, true, true, false},
		"api 9000 -otr":             {true, true, true, true},
		"api 9000 -chat-only":       {},
		"api 9000 -read-only":       {},
		"api 9000 -commands":        {true, false, false, false},
		"api 9000 -queries -otr":    {false, false, true, true},
		"api 9000 -all -sync-reads": {true, true, true, false},
	} {
		c, err := relayConfig(strings.Fields(args))
		if got := [4]bool{c.Commands, c.Moderate, c.Queries, c.OTR}; err != nil || got != want {
			t.Error(args, got, err)
		}
	}
	for _, args := range []string{"api 9000 -chat-only -otr", "api 9000 -read-only -otr", "api 9000 -channel=#go -otr"} {
		if _, err := relayConfig(strings.Fields(args)); err == nil {
			t.Error("accepted", args)
		}
	}
}

func TestRelayConfiguration(t *testing.T) {
	for _, args := range []string{"api 9000 0.0.0.0", "tls.api 9000", "api -1", "api 0", "api 9000 example.com", "api 9000 127.0.0.1 unexpected", "api 9000 -channel=", "api 9000 -server=", "api 9000 -read-only -commands", "api 9000 -read-only -queries", "api 9000 -read-only -sync-reads", "api 9000 -read-only -moderate"} {
		if _, err := relayConfig(strings.Fields(args)); err == nil {
			t.Error(args)
		}
	}
	for _, args := range []string{"api 9000", "api 9000 100.64.1.1 -allow-plain", "tls.api 9000 chain.pem key.pem ::1"} {
		if _, err := relayConfig(strings.Fields(args)); err != nil {
			t.Error(args, err)
		}
	}
}

func TestRelayCommandsStayLocal(t *testing.T) {
	a, n := scriptFixture(t, nil)
	n.profile.Backend = "weechat"
	for _, cmd := range []string{"/relay status", "/remote help", "/IRKKI /RELAY password extra", "/irkki remote add alias http://example.invalid"} {
		a.input.SetText(cmd)
		a.input.done(tcell.KeyEnter)
		if len(a.view(a.selected).Inputs) != 0 || len(a.scriptIn) != 0 || len(a.scriptOut) != 0 {
			t.Fatal("management command escaped", cmd)
		}
	}
	a.dispatch("/relay start")
	if !strings.Contains(a.statusBase, "directly") || a.native.starting {
		t.Fatal("noninteractive relay command accepted")
	}
}

type delayedRelayHistory struct {
	*webRelay
	release chan struct{}
}

func (r *delayedRelayHistory) Older(id relay.ID, before uint64, limit int) (relayapi.HistoryPage, error) {
	<-r.release
	return relayapi.HistoryPage{Before: before, Lines: []relayapi.Line{{Cursor: 6, At: time.Now(), Text: "stale history"}}}, nil
}

func TestRemoteHistoryRejectsReboundChannel(t *testing.T) {
	a, n := workflowFixture(t)
	n.profile.Backend = "irkki"
	r := &delayedRelayHistory{webRelay: &webRelay{}, release: make(chan struct{})}
	n.relay = r
	n.remote = map[string]relay.ID{"room": 2}
	n.ids = map[relay.ID]string{2: "room"}
	n.remoteWindows = map[relay.ID]remoteWindow{2: {more: true}}
	b := n.state.Buffer("room")
	b.Add(core.Entry{At: time.Now(), Text: "latest", RelayCursor: 7})
	runSim(t, a)
	a.ui.QueueUpdate(func() {
		a.requestHistory(n, "room", true)
		if !n.historyPending["room"] {
			t.Error("expected pending request")
		}
		n.ids = map[relay.ID]string{8: "room"}
		n.remote["room"] = 8
		close(r.release)
	})
	waitSim(t, a, func() bool { return !n.historyPending["room"] })
	a.ui.QueueUpdate(func() {
		if len(b.Entries) != 1 || b.Entries[0].Text != "latest" {
			t.Error("stale history applied")
		}
	})
}

func TestRemoteRosterRevisions(t *testing.T) {
	a, n := workflowFixture(t)
	n.profile.Backend = "irkki"
	n.ids = map[relay.ID]string{}
	n.remote = map[string]relay.ID{}
	n.groups = map[string]relay.Group{}
	b := relayapi.Buffer{ID: 1, Network: 2, Target: 3, Name: "#go", Nick: "me"}
	update := func(text string) {
		t.Helper()
		b.Lines = []relayapi.Line{{Text: text}}
		body, err := json.Marshal(relayapi.State{Epoch: "session", Buffers: []relayapi.Buffer{b}})
		if err != nil {
			t.Fatal(err)
		}
		a.irkkiState(n, body)
		name := n.ids[b.Binding()]
		if name == "" || n.state.Buffer(name).Entries[0].Text != text {
			t.Fatal("missing line", text)
		}
		if got := n.state.Roster.Members(name); len(got) != len(b.Members) || len(got) > 0 && (got[0].Nick != b.Members[0].Nick || got[0].Prefix != b.Members[0].Prefix) {
			t.Fatalf("%s: got %+v, want %+v", text, got, b.Members)
		}
	}
	b.Members = []relayapi.Member{{Nick: "ann"}}
	update("initial")
	update("line only")
	b.Members[0].Prefix = "+"
	update("voice")
	b.Members[0].Nick = "bob"
	update("rename")
	b.Target = 4
	update("rebind")
	b.Members = nil
	update("last member left")
}

func entryText(b *core.Buffer) string {
	var out strings.Builder
	for _, e := range b.Entries {
		out.WriteString(e.Text + "\n")
	}
	return out.String()
}

// An IRC server that welcomes whoever signs in and lets them join.
func welcomingServer(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			t.Cleanup(func() { c.Close() })
			go func() {
				lines := bufio.NewScanner(c)
				for lines.Scan() {
					switch word, rest, _ := strings.Cut(lines.Text(), " "); word {
					case "CAP":
						if strings.HasPrefix(rest, "LS") {
							fmt.Fprint(c, ":s CAP * LS :\r\n")
						}
					case "USER":
						fmt.Fprint(c, ":s 001 me :Welcome\r\n:s 376 me :End\r\n")
					case "PING":
						fmt.Fprintf(c, ":s PONG s %s\r\n", rest)
					case "JOIN":
						fmt.Fprintf(c, ":me!u@h JOIN %s\r\n:s 366 me %s :End\r\n", rest, rest)
					}
				}
			}()
		}
	}()
	return l.Addr().String()
}

// testGuestCertificate runs /server cert on a host from a guest.
func testGuestCertificate(t *testing.T, host, guest *app, remote *network, send func(*app, string)) {
	t.Helper()
	address := expiredServer(t)
	host.ui.QueueUpdate(func() {
		host.persist = true
		host.profiles = append(host.profiles, core.Profile{ID: "guarded", Name: "guarded", Address: address, Nick: "me"})
		if err := host.commitProfiles(); err != nil {
			t.Error(err)
		}
	})
	pin := func() string {
		var out string
		host.ui.QueueUpdate(func() {
			p, _ := host.savedProfile("guarded")
			out = p.PinnedCertificate()
		})
		return out
	}
	send(guest, "/remote run home server cert guarded")
	waitSim(t, guest, func() bool { return trustField(guest) != nil })
	guest.ui.QueueUpdate(func() {
		text := consoleText(guest)
		if !strings.Contains(text, "expired") || !strings.Contains(text, address) || strings.Contains(text, "guarded-id") {
			t.Error(text)
		}
	})
	if pin() != "" {
		t.Fatal("pinned before being trusted")
	}
	guest.ui.QueueUpdateDraw(func() {
		field := trustField(guest)
		field.SetText("y")
		trustKey(field, tcell.KeyEnter)
	})
	waitSim(t, guest, func() bool { return strings.Contains(consoleText(guest), "Pinned on home") && !remote.hostBusy })
	if pin() == "" {
		t.Fatal("not pinned on the host")
	}
	host.ui.QueueUpdate(func() {
		if !strings.Contains(consoleText(host), "A relay guest pinned a certificate for guarded") {
			t.Error("not noted", consoleText(host))
		}
		if host.pages.HasPage("dialog") {
			t.Error("the host was asked something")
		}
	})
	send(guest, "/remote run home server unpin guarded")
	waitSim(t, guest, func() bool { return strings.Contains(consoleText(guest), "Pin removed on home") && !remote.hostBusy })
	if pin() != "" {
		t.Error("still pinned on the host")
	}
	// The rest of the caller counts the host's servers.
	host.ui.QueueUpdate(func() {
		host.profiles = slices.DeleteFunc(host.profiles, func(p core.Profile) bool { return p.ID == "guarded" })
		if err := host.commitProfiles(); err != nil {
			t.Error(err)
		}
		host.persist = false
	})
}
