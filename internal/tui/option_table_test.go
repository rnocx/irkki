package tui

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/relay"
)

type tableSession struct {
	completionSession
	on     atomic.Bool
	writes atomic.Int32
}

func (*tableSession) OptionsAvailable() bool { return true }
func (s *tableSession) Request(path string, _ any) (relay.Response, error) {
	if path == "POST /api/completion" {
		raw, _ := json.Marshal(map[string]any{"list": relay.ManagedOptions})
		return relay.Response{Body: raw}, nil
	}
	o := relay.Option{Name: strings.TrimPrefix(path, "GET /api/options/"),
		Type: "boolean", Value: s.on.Load(), Default: false}
	raw, err := json.Marshal(o)
	return relay.Response{Body: raw}, err
}
func (s *tableSession) Input(id relay.ID, line string) error {
	s.writes.Add(1)
	s.on.Store(id == 7 && line == "/set irc.look.smart_filter on")
	return nil
}
func TestOptionWindow(t *testing.T) {
	a, n := workflowFixture(t)
	s := new(tableSession)
	n.profile.Backend = "weechat"
	n.relay = s
	n.remote = map[string]relay.ID{"core.weechat": 7}
	a.selected = selection{n, "core.weechat"}
	runSim(t, a)
	a.ui.QueueUpdateDraw(func() { a.dispatch("/fset irc.look.smart_filter") })
	var table *tview.Table
	waitSim(t, a, func() bool {
		table, _ = a.ui.GetFocus().(*tview.Table)
		return table != nil && table.GetRowCount() > 2
	})
	key := func(k tcell.Key, r rune) { a.ui.QueueEvent(tcell.NewEventKey(k, r, 0)) }
	key(tcell.KeyRune, ' ')
	key(tcell.KeyRune, 'm')
	waitSim(t, a, func() bool { return table.GetRowCount() == 2 && table.GetCell(1, 2).Text == "on" })
	if s.writes.Load() != 0 {
		t.Fatal("edit sent before apply")
	}
	key(tcell.KeyRune, 'r')
	waitSim(t, a, func() bool { return table.GetRowCount() == 1 })
	key(tcell.KeyRune, 'm')
	key(tcell.KeyEnter, 0)
	key(tcell.KeyCtrlS, 0)
	waitSim(t, a, func() bool { return s.on.Load() && !strings.Contains(table.GetCell(1, 0).Text, "•") })
	key(tcell.KeyEsc, 0)
	waitSim(t, a, func() bool { return !a.pages.HasPage("dialog") })
	if s.writes.Load() != 1 {
		t.Fatal("expected one write")
	}
}

func TestOptionWindowResizeAndFilter(t *testing.T) {
	a := newApp()
	t.Cleanup(a.cancel)
	w, _ := a.openOptionWindow("Home relay", "")
	for i := range 1125 {
		name := fmt.Sprintf("plugins.var.python.test.%04d", i)
		o := relay.Option{Name: name, Type: "string", Value: "sample", Default: ""}
		w.rows = append(w.rows, relay.OptionRow{Option: o, Draft: o.Text()})
	}
	_, lines := drawDialog(t, a, 80, 24)
	for _, label := range []string{"WeeChat settings", "Option", "Default", "Ctrl+S", "1125 options"} {
		if !contains(lines, label) {
			t.Fatalf("missing %s at 80x24", label)
		}
	}
	w.edit()
	w.editor.SetText("pending")
	_, lines = drawDialog(t, a, 54, 18)
	if contains(lines, "Default") || w.editor.GetText() != "pending" {
		t.Fatal("narrow view or editor contents")
	}
	w.key(tcell.NewEventKey(tcell.KeyEnter, 0, 0))
	w.filter.SetText("python.test.1124")
	if w.selected() == nil || w.selected().Name != "plugins.var.python.test.1124" {
		t.Fatal("filter failed")
	}
	w.filter.SetText("")
	if w.rows[0].Draft != "pending" || w.rows.Pending() != 1 {
		t.Fatal("lost edit when filtering")
	}
}
