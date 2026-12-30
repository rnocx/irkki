//go:build cgo && !ci

package gioui

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
)

type scriptListRelay struct{ relay.Session }

func (*scriptListRelay) Request(path string, body any) (relay.Response, error) {
	if path != "GET /api/scripts" {
		return relay.Response{}, nil
	}
	return relay.Response{Body: json.RawMessage(`[{"name":"highmon.pl","version":"2"}]`)}, nil
}

func TestWeeChatDesktopControls(t *testing.T) {
	a, err := newApp()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.unwatchOTR)
	a.mgr.Lock()
	a.startScriptsIn(t.TempDir())
	t.Cleanup(a.stopScripts)
	n := a.netOf(a.mgr.Add(core.Profile{ID: "test", Name: "Remote", Backend: "weechat"}))
	n.Relay = &scriptListRelay{}
	n.Ready = true
	a.selectBuffer(n, "#go")
	a.openBufferContext(n, "#go")
	labels := menuLabels(a)
	for _, want := range []string{"Close in Irkki", "Close in WeeChat", "Leave channel", "Clear local transcript"} {
		if !strings.Contains(labels, want) {
			t.Error(labels)
		}
	}
	a.closeMenu()
	a.submit("/irkki help join")
	if i, _ := a.helpPane.view.Selected(); !a.onHelp() || i.Name != "/join" {
		t.Error("missing local help")
	}
	a.selectBuffer(n, "#go")
	a.submit("/script weechat")
	a.mgr.Unlock()
	waitFor(t, a, "remote scripts", func() bool { return !a.scripts.busy && len(a.scripts.ui.remote) == 1 })
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if a.scripts.ui.remote[0].Name != "highmon.pl" || len(a.scripts.rows) != 0 {
		t.Error("remote script entered local registry")
	}
	a.closeScripts()
	a.mgr.OnRelayClosing(n.Network, "#go")
	if a.sel.name != "Server" {
		t.Error("selection retained after remote close")
	}
}

func TestWeeChatDesktopSettings(t *testing.T) {
	a, err := newApp()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.unwatchOTR)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.mgr.Persist = false
	n := a.netOf(a.mgr.Add(core.Profile{ID: "remote", Name: "Remote", Backend: "weechat"}))
	n.Relay = &scriptListRelay{}
	n.Ready = true
	a.selectBuffer(n, "Server")
	a.submit("/settings weechat")
	if a.dlg == nil || len(a.dlg.rows) < 2 {
		t.Fatal("missing settings")
	}
	a.dlg.rows[0].check.Value = true
	for _, action := range a.dlg.actions {
		if action.primary {
			action.run()
		}
	}
	if !n.Profile.WeeChat.LocalCompletion {
		t.Fatal("settings were not applied")
	}
	a.submit("/networks")
	if !strings.Contains(menuLabels(a), "Other server") {
		t.Fatal(menuLabels(a))
	}
}
