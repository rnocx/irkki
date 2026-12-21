package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rivo/tview"

	"github.com/rnocx/irkki/internal/core"
)

func TestCatchUpFilterScope(t *testing.T) {
	a := renderFixture(t)
	a.visual.CatchUp = true
	other := selection{a.networks[1], "#go"}
	other.n.state.Buffer(other.name).Add(core.Entry{ID: "o2", At: time.Now(), Text: "<bob> me: ping", Highlight: true, Unread: true, Live: true})
	classicScreen(a, 112)
	a.toggleSaved(2)
	a.visual.CatchUpMode = catchOnly
	if rows := a.catchRows(panelUnread); len(rows) != 0 {
		t.Fatal("empty inclusion list should show nothing", rows)
	}
	a.visual.CatchUpChannels = []core.CatchUpChannel{{Profile: "oftc", Buffer: "#GO"}}
	for _, kind := range []panelKind{panelUnread, panelMentions} {
		rows := a.catchRows(kind)
		if len(rows) != 1 || rows[0].ref.target != other {
			t.Fatal("expected only oftc/#go", rows)
		}
	}
	if grid := classicScreen(a, 112); !strings.Contains(grid, "Catch up 1") || !strings.Contains(grid, "alice") {
		t.Fatal(grid)
	}
	a.dispatch("/saved")
	if len(a.chrome.panel.rows) != 1 {
		t.Fatal("filter hid a saved line")
	}
	a.showPanel(panelClosed, "")
	a.visual.CatchUpMode = catchExclude
	if grid := classicScreen(a, 112); !strings.Contains(grid, "Catch up 3") {
		t.Fatal(grid)
	}
	for _, kind := range []panelKind{panelUnread, panelMentions} {
		rows := a.catchRows(kind)
		if slices.ContainsFunc(rows, func(row catchRow) bool { return row.ref.target == other }) || !slices.ContainsFunc(rows, func(row catchRow) bool { return row.ref.target.name == "alice" }) {
			t.Fatal("excluded channel or private message mismatch", rows)
		}
	}
	if !a.catchUpIncludes(a.selected) {
		t.Fatal("libera/#go should remain visible")
	}
	a.visual.CatchUpMode = ""
	if len(a.catchRows(panelUnread)) != 4 {
		t.Fatal("all buffers should ignore selections")
	}
}

func TestCatchUpFilterSettings(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := renderFixture(t)
	a.persist = true
	a.visual.CatchUp = true
	closed := core.CatchUpChannel{Profile: "offline", Buffer: "#old"}
	a.visual.CatchUpChannels = []core.CatchUpChannel{closed}
	classicScreen(a, 112)
	a.dispatch("/catchup filter")
	f := a.frontForm()
	if f == nil {
		t.Fatal("no filter dialog")
	}
	grid := classicScreen(a, 112)
	for _, label := range []string{"libera / #go", "libera / #linux", "oftc / #debian", "offline / #old (closed)"} {
		if !strings.Contains(grid, label) {
			t.Fatal(grid)
		}
	}
	f.GetFormItem(0).(*tview.DropDown).SetCurrentOption(1)
	for _, i := range []int{1, 2, 3} {
		f.GetFormItem(i).(*tview.Checkbox).SetChecked(true)
	}
	pressButton(f, "Save")
	if len(a.visual.CatchUpChannels) != 4 || !slices.Contains(a.visual.CatchUpChannels, closed) {
		t.Fatal(a.visual.CatchUpChannels)
	}
	b := newApp()
	t.Cleanup(b.cancel)
	b.loadVisual()
	if b.visual.CatchUpMode != catchOnly || !slices.Equal(a.visual.CatchUpChannels, b.visual.CatchUpChannels) {
		t.Fatal("filter did not persist", b.visual.CatchUpChannels)
	}
	a.dispatch("/catchup filter")
	f = a.frontForm()
	f.GetFormItem(0).(*tview.DropDown).SetCurrentOption(2)
	pressButton(f, "Cancel")
	if a.visual.CatchUpMode != catchOnly {
		t.Fatal("cancel changed filter")
	}
}
