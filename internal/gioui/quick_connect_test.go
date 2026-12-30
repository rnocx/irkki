//go:build cgo && !ci

package gioui

import (
	"strings"
	"testing"

	"gioui.org/io/key"
)

func TestConnectByProfileName(t *testing.T) {
	r := newKeyRig(t)
	a := r.a
	a.mgr.Lock()
	nets, names := a.savedNetworks()
	target := nets[len(nets)-1]
	name := names[len(names)-1]
	target.Status = "Offline"
	a.selectBuffer(nets[0], "Server")
	a.submit("/connect no such profile")
	if a.sel.net != nets[0] || a.connect.open {
		t.Error("an unknown name should only explain itself")
	}
	a.submit("/connect " + strings.ToUpper(name))
	if a.sel.net != target || a.sel.name != "Server" || a.connect.open {
		t.Errorf("/connect %s selected %v", name, a.sel)
	}
	a.input.SetText("/connect " + strings.ToLower(name[:3]))
	n := len([]rune(a.input.Text()))
	a.input.SetCaret(n, n)
	a.mgr.Unlock()
	r.frames(2)
	r.key(key.NameTab, 0)
	if got := a.input.Text(); !strings.HasPrefix(got, "/connect "+name[:3]) {
		t.Errorf("Tab gave %q", got)
	}
}
