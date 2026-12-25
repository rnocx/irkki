//go:build cgo && !ci

package gioui

import (
	"context"
	"image/color"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/injected"
	"github.com/rnocx/irkki/internal/session"
)

type readOnlyInjected struct{ demoInjected }

func (*readOnlyInjected) APIScopeAllowed(scope string) bool { return scope == "read" }

func TestInjectedNetworkMenusAndTab(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	root := a.netOf(a.mgr.Network("demo-injected"))
	child := a.netOf(a.mgr.Network("demo-injected/relay/irc:Ergo"))
	if got := itemNames(a.injectedMenu(root)); got != "Add network…,Networks…,Refresh networks" {
		t.Errorf("account menu: %s", got)
	}
	if got := itemNames(a.injectedMenu(child)); got != "Disconnect network,Reconnect network,Edit network…,Remove network…" {
		t.Errorf("network menu: %s", got)
	}
	if a.injectedMenu(a.netOf(a.mgr.Network("demo-libera"))) != nil || a.injectedMenu(a.netOf(a.mgr.Network("demo-soju"))) != nil {
		t.Error("Injected entries elsewhere")
	}
	// Its networks have no connection of their own to drop.
	a.openNetworkContext(child)
	for _, it := range a.menu.items {
		if it.label == "Reconnect" || it.label == "Disconnect" {
			t.Errorf("local %s on an Injected network", it.label)
		}
	}

	a.selectBuffer(child, "Server")
	a.submit("/networks")
	if !a.connect.open || a.connect.sel != "demo-injected" || a.connect.tab != tabNetworks {
		t.Fatalf("/networks: open=%v sel=%q tab=%d", a.connect.open, a.connect.sel, a.connect.tab)
	}
	if !slices.Contains(a.visibleTabs(), tabNetworks) {
		t.Error("no Networks tab for Injected")
	}

	// A token without manage keeps the list and nothing that changes it.
	root.ShowInjected(&readOnlyInjected{demoInjected{list: []injected.Network{{ID: "1", Name: "Ergo", Host: "irc.ergo.chat", Port: 6697}}}},
		map[string]*session.Network{"1": child.Network})
	if got := itemNames(a.injectedMenu(root)); got != "Networks…,Refresh networks" {
		t.Errorf("read-only account menu: %s", got)
	}
	if a.injectedMenu(child) != nil {
		t.Error("read-only network menu")
	}
	a.openInjectedEditor(root, "")
	a.confirmRemoveInjected(root, "1")
	if a.dlg != nil || a.notice == nil || !strings.Contains(a.notice.text, "manage scope") {
		t.Error("changes offered without the manage scope")
	}
}

func TestInjectedNetworkDialogs(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	root := a.netOf(a.mgr.Network("demo-injected"))

	a.openInjectedEditor(root, "")
	d := a.dlg
	d.actions[1].run()
	if d.err == "" || a.dlg != d {
		t.Fatal("an empty network was accepted")
	}

	a.closeDialog()
	a.openInjectedEditor(root, "1")
	row := func(label string) *dlgRow {
		for _, r := range a.dlg.rows {
			if r.label == label {
				return r
			}
		}
		t.Fatal("no row " + label)
		return nil
	}
	if row("Server").ed.Text() != "irc.ergo.chat" || row("Auto-join").ed.Text() != "#ergo" || row("SASL password").ed.Text() != "" ||
		!strings.HasPrefix(row("SASL password").hint, "set") || !strings.Contains(row("Perform").hint, "2 commands") {
		t.Error("editor not filled from the listed network")
	}
	a.closeDialog()

	a.confirmRemoveInjected(root, "2")
	if a.dlg == nil || !strings.Contains(a.dlg.paras[0], "tilde") {
		t.Fatal("removal is not confirmed")
	}
}

func TestInjectedFormBuild(t *testing.T) {
	n, problem := injectedForm{host: " irc.example ", nick: "me", tls: true}.build(injected.Network{})
	if problem != "" || n.Host != "irc.example" || n.Port != 6697 || n.AutoJoinChannels != nil || n.PerformCommands != nil {
		t.Errorf("new: %+v %q", n, problem)
	}
	old := injected.Network{ID: "1", AutoJoinChannels: []string{"#a"}, PerformCommandCount: 2, HasPassword: true}
	base := injectedForm{host: "h", port: "6667", nick: "me", autoJoin: "#a, #b"}
	n, _ = base.build(old)
	if n.ID != "1" || n.Password != "" || !slices.Equal(n.AutoJoinChannels, []string{"#a", "#b"}) || n.PerformCommands != nil {
		t.Errorf("edit: %+v", n)
	}
	f := base
	f.autoJoin, f.clearPerform = "", true
	n, _ = f.build(old)
	if n.AutoJoinChannels == nil || len(n.AutoJoinChannels) != 0 || n.PerformCommands == nil || len(n.PerformCommands) != 0 {
		t.Errorf("clearing: %#v %#v", n.AutoJoinChannels, n.PerformCommands)
	}
	f = base
	f.perform = "MODE me +i\n\n MSG NickServ hi "
	if n, _ = f.build(old); !slices.Equal(n.PerformCommands, []string{"MODE me +i", "MSG NickServ hi"}) {
		t.Errorf("commands: %q", n.PerformCommands)
	}
	for _, bad := range []injectedForm{{nick: "n"}, {host: "h"}, {host: "a b", nick: "n"}, {host: "h", port: "70000", nick: "n"}, {host: "h", nick: "a b"}} {
		if _, problem := bad.build(injected.Network{}); problem == "" {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestInjectedDotAndMenuFollowTheNetworkState(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	child := a.netOf(a.mgr.Network("demo-injected/relay/irc:Ergo"))
	for _, tc := range []struct {
		status  string
		dot     color.NRGBA
		actions string
	}{
		{"connected", a.col.Accent, "Disconnect network,Reconnect network"},
		{"connecting", a.col.ANSI[3], "Disconnect network"},
		{"disconnected", a.col.Muted, "Connect network"},
		{"error", a.col.ANSI[1], "Connect network"},
	} {
		child.UpstreamState = tc.status
		if got := a.dotColor(child); got != tc.dot {
			t.Errorf("%s: dot %v, want %v", tc.status, got, tc.dot)
		}
		if got := itemNames(a.injectedMenu(child)); got != tc.actions+",Edit network…,Remove network…" {
			t.Errorf("%s: menu %s", tc.status, got)
		}
	}
	child.UpstreamState = "disconnected"
	a.selectBuffer(child, "Server")
	if _, sub := a.bufferTitle(); sub != "Disconnected on Injected" {
		t.Errorf("header: %q", sub)
	}
	if got := a.snapshot(child).Status; got != "Disconnected" {
		t.Errorf("/netstatus: %q", got)
	}
	// Other networks keep the dot of their own connection.
	soju := a.netOf(a.mgr.Network("demo-soju/soju/3"))
	if a.dotColor(soju) != a.phaseColor(soju.Phase()) {
		t.Error("bouncer dot changed")
	}
}

type recordingInjected struct {
	demoInjected
	calls chan string
}

func (r *recordingInjected) DisconnectNetwork(_ context.Context, id string) error {
	r.calls <- "disconnect " + id
	return nil
}

func (r *recordingInjected) ReconnectNetwork(_ context.Context, id string) error {
	r.calls <- "reconnect " + id
	return nil
}

func TestInjectedDisconnectAndReconnectActOnTheNetwork(t *testing.T) {
	a := demoApp(t)
	a.demo = false // the Injected API here is the recorder below
	rec := &recordingInjected{calls: make(chan string, 8)}
	a.mgr.Lock()
	root := a.netOf(a.mgr.Network("demo-injected"))
	child := a.netOf(a.mgr.Network("demo-injected/relay/irc:Ergo"))
	root.ShowInjected(rec, map[string]*session.Network{"1": child.Network})
	a.mgr.Unlock()
	expect := func(want string, do func()) {
		t.Helper()
		a.mgr.Lock()
		do()
		ready, listed := root.Ready, child.Listed()
		a.mgr.Unlock()
		if !ready || !listed {
			t.Errorf("%s: the account was disconnected", want)
		}
		select {
		case got := <-rec.calls:
			if got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("nothing asked of Injected for " + want)
		}
	}
	expect("disconnect 1", func() { a.disconnect(child) }) // the footer button
	expect("disconnect 1", func() { a.selectBuffer(child, "Server"); a.submit("/disconnect") })
	expect("reconnect 1", func() { a.submit("/reconnect") })
	// Closing the Server buffer only hides the group: nothing goes to Injected.
	for _, closeIt := range []func(){a.closeBuffer, func() { a.submit("/close") }} {
		a.mgr.Lock()
		a.selectBuffer(child, "Server")
		if !child.Listed() {
			t.Error("opening the group did not bring it back")
		}
		closeIt()
		if child.Listed() || !root.Listed() || !root.Ready || a.sel.net != root {
			t.Errorf("after close: group listed=%v account listed=%v", child.Listed(), root.Listed())
		}
		a.mgr.Unlock()
	}
	select {
	case got := <-rec.calls:
		t.Errorf("closing asked Injected to %q", got)
	case <-time.After(100 * time.Millisecond):
	}

	a.mgr.Lock()
	defer a.mgr.Unlock()
	for n, want := range map[*network]string{
		child:                                 "Disconnect Ergo on Injected",
		root:                                  "Disconnect from Injected",
		a.netOf(a.mgr.Network("demo-libera")): "Disconnect",
		a.netOf(a.mgr.Network("demo-soju/soju/3")): "Disconnect",
	} {
		if got := disconnectLabel(n); got != want {
			t.Errorf("%s: label %q, want %q", n.Label(), got, want)
		}
	}
	a.openBufferContext(child, "Server")
	if got := itemNames(a.menu.items); !strings.Contains(got, "Disconnect Ergo on Injected") {
		t.Errorf("Server menu: %s", got)
	}
	// The account's own Server buffer disconnects Irkki from it.
	a.selectBuffer(root, "Server")
	a.submit("/disconnect")
	if root.Ready || len(rec.calls) != 0 {
		t.Error("the account stayed connected")
	}
}
