//go:build cgo && !ci

package gioui

import (
	"slices"
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/session"
)

func itemNames(items []menuItem) string {
	var out []string
	for _, it := range items {
		out = append(out, it.label)
	}
	return strings.Join(out, ",")
}

func TestSojuNetworkMenusAndTab(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	soju := a.netOf(a.mgr.Network("demo-soju"))
	child := a.netOf(a.mgr.Network("demo-soju/soju/3"))
	if got := itemNames(a.bouncerMenu(soju)); got != "Add network…,Networks…,Refresh networks" {
		t.Errorf("account menu: %s", got)
	}
	if got := itemNames(a.bouncerMenu(child)); got != "Edit network…,Remove network…" {
		t.Errorf("network menu: %s", got)
	}
	if a.bouncerMenu(a.netOf(a.mgr.Network("demo-libera"))) != nil {
		t.Error("a direct connection has no bouncer entries")
	}

	a.selectBuffer(child, "Server")
	a.submit("/networks")
	if !a.connect.open || a.connect.sel != "demo-soju" || a.connect.tab != tabNetworks {
		t.Fatalf("/networks: open=%v sel=%q tab=%d", a.connect.open, a.connect.sel, a.connect.tab)
	}
	if !slices.Contains(a.visibleTabs(), tabNetworks) {
		t.Error("no Networks tab for soju")
	}
	a.selectConn("demo-libera")
	if slices.Contains(a.visibleTabs(), tabNetworks) {
		t.Error("Networks tab on a direct connection")
	}
}

func TestSojuNetworkDialogs(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	soju := a.netOf(a.mgr.Network("demo-soju"))

	a.openUpstreamEditor(soju, "")
	d := a.dlg
	d.actions[1].run()
	if d.err == "" || a.dlg != d {
		t.Fatal("an empty network was accepted")
	}
	d.rows[0].ed.SetText("New")
	d.rows[1].ed.SetText("irc.new.example")
	d.actions[1].run()
	// The demo has no server: the refusal stays in the dialog, which can retry.
	if a.dlg != d || !strings.Contains(d.err, "no server") || d.actions[1].disabled {
		t.Errorf("refusal not shown: err=%q", d.err)
	}
	a.closeDialog()

	a.openUpstreamEditor(soju, "3")
	rows := a.dlg.rows
	if rows[1].ed.Text() != "irc.rizon.net" || rows[2].ed.Text() != "6667" || rows[3].check.Value || rows[4].ed.Text() != "rnocx_" || rows[7].ed.Text() != "" {
		t.Error("editor not filled from the bouncer's attributes")
	}
	a.closeDialog()

	a.confirmRemoveUpstream(soju, "3")
	if a.dlg == nil || !strings.Contains(a.dlg.paras[0], "Rizon") {
		t.Fatal("removal is not confirmed")
	}
	if _, ok := soju.Upstream("3"); !ok {
		t.Error("removed before confirming")
	}
}

func TestUpstreamFormBuild(t *testing.T) {
	old := session.Upstream{}
	old.ID, old.Nickname, old.Realname = "4", "alex", "Alex"
	u, problem := upstreamForm{name: " Libera ", host: "irc.libera.chat", tls: true}.build(old)
	if problem != "" || u.ID != "4" || u.Name != "Libera" || u.Port != 6697 || !slices.Equal(u.Clear, []string{"nickname", "realname"}) {
		t.Errorf("%+v %q", u, problem)
	}
	for _, f := range []upstreamForm{{host: "h"}, {name: "n"}, {name: "n", host: "a b"}, {name: "n", host: "h", port: "70000"}, {name: "n", host: "h", nick: "a b"}} {
		if _, problem := f.build(session.Upstream{}); problem == "" {
			t.Errorf("accepted %+v", f)
		}
	}
}
