//go:build !noweb

package tui

import (
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
)

func TestIrkkiRelayTerminals(t *testing.T) {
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
	n.state.Roster.ReplaceMembers(channel, []irc.Member{{Nick: "me"}, {Nick: "ann"}})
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
	send(host, fmt.Sprintf("/relay add api %d", port))
	send(host, "/relay password")
	save(host, 2)
	waitSim(t, host, func() bool { return !host.native.saving })
	send(host, "/relay start")
	waitSim(t, host, func() bool { return host.native.server.Running() })
	send(host, "/web stop")
	send(guest, fmt.Sprintf("/remote add home http://127.0.0.1:%d", port))
	save(guest, 1)
	waitSim(t, guest, func() bool { return strings.Contains(guest.statusBase, "Remote saved") })
	send(guest, "/remote connect home")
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
	host.ui.QueueUpdate(func() {
		if host.selected.name != "Server" || n.state.Buffer(channel).Unread != 2 {
			t.Error("remote affected host selection or reads")
		}
	})
	send(guest, "/remote disconnect home")
	send(host, "/relay stop")
	host.ui.QueueUpdate(func() {
		if host.native.server != nil || host.web != nil {
			t.Error("relay did not release its view")
		}
	})
}

func TestRelayConfiguration(t *testing.T) {
	for _, args := range []string{"api 9000 0.0.0.0", "tls.api 9000", "api -1", "api 0", "api 9000 example.com", "api 9000 127.0.0.1 unexpected"} {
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
