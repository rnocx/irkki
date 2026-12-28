//go:build integration && cgo && !ci

package gioui

import (
	"strconv"
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/bouncertest"
)

func TestLiveBouncer(t *testing.T) {
	for _, kind := range []string{"soju", "znc"} {
		t.Run(kind, func(t *testing.T) {
			port := bouncertest.Peer(t)
			p, password := bouncertest.Start(t, kind, port)
			a := testApp(t)
			t.Cleanup(a.mgr.Shutdown)
			a.mgr.Lock()
			a.connectProfile(p, password)
			parent := a.netOf(a.mgr.Network("local"))
			a.mgr.Unlock()
			waitFor(t, a, "account", func() bool { return parent.Ready })
			if kind == "soju" {
				a.mgr.Lock()
				a.openUpstreamEditor(parent, "")
				d := a.dlg
				d.rows[0].ed.SetText("net0")
				d.rows[1].ed.SetText("127.0.0.1")
				d.rows[2].ed.SetText(strconv.Itoa(port))
				d.rows[3].check.Value = false
				d.rows[4].ed.SetText("tester")
				d.actions[1].run()
				a.mgr.Unlock()
			}
			var child *network
			waitFor(t, a, "bound network", func() bool {
				rows := parent.Upstreams()
				if len(rows) != 1 || rows[0].Child == nil || rows[0].Name != "net0" || a.dlg != nil {
					return false
				}
				child = a.netOf(rows[0].Child)
				return child.Ready
			})
			a.mgr.Lock()
			a.selectBuffer(child, "Server")
			a.submit("/join #go")
			a.mgr.Unlock()
			waitFor(t, a, "channel message", func() bool {
				for _, e := range child.State.Buffer("#go").Entries {
					if strings.Contains(e.Text, "hello from upstream") {
						return true
					}
				}
				return false
			})
			a.mgr.Lock()
			defer a.mgr.Unlock()
			a.selectBuffer(child, "#go")
			a.submit("/networks")
			if !a.connect.open || a.connect.sel != parent.ID || a.connect.tab != tabNetworks {
				t.Error("/networks did not open the account's Networks tab")
			}
		})
	}
}
