//go:build cgo && !ci && !noweb

package gioui

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/webbridge"
)

func (h relayTestHost) HostNetworks(context.Context) ([]webbridge.HostNetwork, error) {
	return []webbridge.HostNetwork{{ProfileID: "p-one", Name: "One", State: "connected", Network: 1}}, nil
}

func (h relayTestHost) HostChange(_ context.Context, verb, id, channel string) (string, error) {
	h.changes <- strings.TrimSpace(verb + " " + id + " " + channel)
	return "", nil
}

func (h relayTestHost) HostServer(_ context.Context, c webbridge.ServerChange) (string, error) {
	change := c.Verb + " " + c.ProfileID
	for _, value := range []*string{c.Name, c.Address, c.Password} {
		if value != nil {
			change += " " + *value
		}
	}
	h.changes <- change
	return "", nil
}

// hostWindowApp is an app looking at the host's window.
func hostWindowApp(t *testing.T) (*App, relayTestHost, *network, func()) {
	t.Helper()
	a, h, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	publish := func() {
		h.Publish([]webbridge.Network{
			{ID: 1, Name: "alpha", Buffers: []webbridge.Buffer{{ID: 2, Target: 4, Name: "#go", OwnNick: "me"}}},
			{ID: 90, Name: "Irkki", Buffers: []webbridge.Buffer{{ID: 91, Status: true, Host: true, Name: "Irkki"}}},
		})
	}
	publish()
	var root *network
	until(t, a, "the host's window", func() bool {
		root = a.netOf(alpha.Parent)
		return slices.Contains(root.Buffers(), "Irkki")
	})
	a.mgr.Lock()
	a.selectBuffer(root, "Irkki")
	a.mgr.Unlock()
	return a, h, root, s.Stop
}

// Nothing typed or clicked in the host's window acts on this computer, whether
// the link is up or down.
func TestHostWindowKeepsToTheHost(t *testing.T) {
	a, h, root, stop := hostWindowApp(t)
	before, err := os.ReadFile(configPath(t))
	if err != nil {
		t.Fatal(err)
	}
	local := []string{"/relay start", "/relay stop", "/web start", "/vault lock", "/disconnect", "/connect", "/remote remove home",
		"/remote add x https://x.example", "/join #x", "/quit", "/settings", "/script", "/nick other", "hello", "//hello",
		"/server edit One -password=hunter2"}
	refused := func(when string) {
		a.mgr.Lock()
		defer a.mgr.Unlock()
		nets := len(a.mgr.Nets)
		for _, line := range local {
			a.input.SetText("")
			a.submit(line)
			if a.input.Text() != line || a.prompt != nil || a.dlg != nil || a.settings.open {
				t.Error(when, "acted on", line, a.input.Text())
			}
		}
		for _, line := range []string{"/disconnect", "/settings", "/connect"} {
			a.runLine(line)
		}
		a.sendTo(root, "Irkki", "hello", false)
		if len(a.mgr.Nets) != nets || a.prompt != nil || a.settings.open || a.connect.open {
			t.Error(when, "something happened here")
		}
		if a.canPost(a.targetFor(root, "Irkki")) {
			t.Error(when, "a paste or upload could be sent")
		}
		if history := strings.Join(root.view("Irkki").history, "\n"); strings.Contains(history, "hunter2") {
			t.Error(when, "password in history")
		}
	}
	refused("connected:")
	a.mgr.Lock()
	if !root.Ready {
		t.Error("disconnected")
	}
	a.mgr.Unlock()
	select {
	case got := <-h.changes:
		t.Fatal("sent", got)
	case got := <-h.sent:
		t.Fatal("sent", got)
	default:
	}
	stop()
	until(t, a, "the drop", func() bool { return !root.Ready })
	refused("offline:")
	if after, err := os.ReadFile(configPath(t)); err != nil || string(after) != string(before) {
		t.Error("the configuration changed", err)
	}
}

// Host commands and /server reach the host, and the answer appears in the
// window.
func TestHostWindowCommands(t *testing.T) {
	a, h, root, _ := hostWindowApp(t)
	lines := func() string { return strings.Join(root.State.Buffer("Irkki").Lines, "\n") }
	run := func(line, want string) {
		t.Helper()
		a.mgr.Lock()
		a.submit(line)
		a.mgr.Unlock()
		until(t, a, want+" after "+line, func() bool { return strings.Contains(lines(), want) && !a.hostBusy[root.Network] })
	}
	change := func(want string) {
		t.Helper()
		select {
		case got := <-h.changes:
			if !strings.HasPrefix(got, strings.Fields(want)[0]) || !strings.HasSuffix(got, want[strings.Index(want, " ")+1:]) {
				t.Fatal("got", got, "want", want)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("nothing for", want)
		}
	}
	run("/networks", "Host networks")
	run("/disconnect one", "Disconnected One")
	change("disconnect p-one")
	run("/join One #rust", "Joining #rust on One")
	change("join #rust")
	run("/server list", "Servers on home")
	run("/server add two irc.example.org", "Saved two on home")
	change("add two irc.example.org")

	// Removing asks first.
	a.mgr.Lock()
	a.submit("/server remove One")
	a.mgr.Unlock()
	until(t, a, "the question", func() bool { return a.dlg != nil })
	select {
	case got := <-h.changes:
		t.Fatal("removed without asking", got)
	default:
	}
	a.mgr.Lock()
	a.dlg.actions[1].run()
	a.mgr.Unlock()
	change("remove p-one")
}

// The side doors stay shut in the host's window, a mistyped password isn't
// kept, and losing the window leaves nothing that would run here.
func TestHostWindowSideDoors(t *testing.T) {
	a, h, root, _ := hostWindowApp(t)
	before, err := os.ReadFile(configPath(t))
	if err != nil {
		t.Fatal(err)
	}
	a.mgr.Lock()
	for _, line := range []string{"/catchup", "/catchup filter", "/netstatus"} {
		a.input.SetText("")
		a.submit(line)
	}
	a.onPaste("one\ntwo")
	a.reviewPaste("one\ntwo")
	a.chooseShareFile()
	if a.dlg != nil || a.netstat.open {
		t.Error("a side door opened")
	}
	a.submit("/server edit One -account=me hunter2")
	a.mgr.Unlock()
	until(t, a, "the answer", func() bool {
		return !a.hostBusy[root.Network] && strings.Contains(strings.Join(root.State.Buffer("Irkki").Lines, "\n"), "No server by that name")
	})
	a.mgr.Lock()
	if all := strings.Join(append(root.view("Irkki").history, root.State.Buffer("Irkki").Lines...), "\n"); strings.Contains(all, "hunter2") {
		t.Error("password kept")
	}
	// The relay keeps its own row, with its Server buffer, while the window is hidden.
	a.hideRows.irkki = true
	a.input.SetText("/connect one")
	a.mgr.Unlock()
	h.Publish([]webbridge.Network{{ID: 1, Name: "alpha", Buffers: []webbridge.Buffer{{ID: 2, Target: 4, Name: "#go", OwnNick: "me"}}}})
	until(t, a, "the window to go", func() bool { return a.sel.name == "Server" })
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if !a.holdRebound() {
		t.Error("the next Enter would run here", a.input.Text())
	}
	if after, err := os.ReadFile(configPath(t)); err != nil || string(after) != string(before) {
		t.Error("the configuration changed", err)
	}
}

// A network that shares only its server buffer is joined by asking the host.
func TestRelayJoinThroughHost(t *testing.T) {
	a, h, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	// The relay keeps its own row, with its Server buffer, while the window is hidden.
	a.mgr.Lock()
	a.hideRows.irkki = true
	a.mgr.Unlock()
	h.Publish([]webbridge.Network{{ID: 1, Name: "alpha", Buffers: []webbridge.Buffer{{ID: 30, Status: true, Name: "alpha"}}}})
	until(t, a, "the channel to go", func() bool { return !alpha.HasChat("#go") })
	root := func() *network { return a.netOf(alpha.Parent) }
	for _, from := range []func() *network{func() *network { return alpha }, root} {
		a.mgr.Lock()
		a.selectBuffer(from(), "Server")
		a.submit("/join #new")
		a.mgr.Unlock()
		select {
		case got := <-h.changes:
			if got != "join p-one #new" {
				t.Fatal(got)
			}
		case <-time.After(3 * time.Second):
			a.mgr.Lock()
			defer a.mgr.Unlock()
			t.Fatal("not asked", from().State.Buffer("Server").Lines)
		}
	}
}
