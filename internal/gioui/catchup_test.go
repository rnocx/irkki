//go:build cgo && !ci

package gioui

import (
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
)

func TestCatchUpListsUnreadAndMentionsWithFilter(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := demoApp(t)
	a.mgr.Persist = true
	a.catchUp = catchSettings{}
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.submit("/catchup") // off: asks to turn it on
	if a.dlg == nil || a.dlg.title != "Catch up channels" || !a.dlg.rows[0].check.Value {
		t.Fatalf("no enable dialog: %+v", a.dlg)
	}
	action(t, a.dlg, "Save").run()
	if !a.catchUp.enabled || a.dlg != nil {
		t.Fatal("not enabled")
	}
	a.submit("/catchup")
	if a.sel.net != nil || a.sel.name != catchupView {
		t.Fatalf("selection %+v", a.sel)
	}
	unread := a.catchRows(0)
	if len(unread) == 0 || a.catchCount() != len(unread) {
		t.Fatalf("unread rows %d, count %d", len(unread), a.catchCount())
	}
	for i := 1; i < len(unread); i++ {
		if !unread[i-1].priority && unread[i].priority {
			t.Error("highlighted buffers must come first")
		}
	}
	if !strings.Contains(a.catchLabel(unread[0]), "unread") {
		t.Errorf("label %q", a.catchLabel(unread[0]))
	}
	mentions := a.catchRows(1)
	if len(mentions) == 0 {
		t.Fatal("no mention rows")
	}
	for _, r := range mentions {
		if !r.entry.Highlight && isChannel(r.buffer) {
			t.Errorf("not a mention: %+v", r)
		}
	}

	// "Only selected" with nothing selected is empty; selecting one channel shows just it.
	n := unread[0].net
	target := unread[0].buffer
	a.catchUp.mode = "only"
	if len(a.catchRows(0)) != 0 {
		t.Error("only-selected with no channels should be empty")
	}
	if !isChannel(target) {
		t.Skip("first unread buffer is a query")
	}
	a.catchUp.channels = []core.CatchUpChannel{catchChannel(n, target)}
	rows := a.catchRows(0)
	if len(rows) != 1 || rows[0].buffer != target {
		t.Errorf("only %s: %+v", target, rows)
	}
	a.catchUp.mode = "exclude"
	for _, r := range a.catchRows(0) {
		if r.buffer == target && r.net == n {
			t.Error("excluded channel still listed")
		}
	}
	// Clicking a row opens its buffer, and the filter round-trips through config.
	a.catchUp.mode = ""
	a.selectBuffer(rows[0].net, rows[0].buffer)
	if a.sel.net != n || a.sel.name != target {
		t.Error("jump failed")
	}
	a.openCatchFilter(false)
	for _, r := range a.dlg.rows {
		if r.text == n.Label()+" / "+target {
			r.check.Value = true
		}
	}
	a.dlg.rows[1].sel = 1
	action(t, a.dlg, "Save").run()
	a.mgr.Unlock()
	deadline := time.Now().Add(20 * time.Second)
	var cfg core.Config
	for time.Now().Before(deadline) {
		cfg, _ = core.LoadConfig()
		if cfg.Theme.CatchUp && cfg.Theme.CatchUpMode == "only" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	a.mgr.Lock()
	if !cfg.Theme.CatchUp || cfg.Theme.CatchUpMode != "only" || len(cfg.Theme.CatchUpChannels) != 1 || cfg.Theme.CatchUpChannels[0].Buffer != target {
		t.Errorf("saved %+v", cfg.Theme)
	}
}
