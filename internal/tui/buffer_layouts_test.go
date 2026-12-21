package tui

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/rnocx/irkki/internal/core"
)

func layoutFixture(t *testing.T) (*app, selection) {
	t.Helper()
	a := renderFixture(t)
	other := selection{a.networks[1], "#go"}
	other.n.state.Buffer("#go").Add(core.Entry{ID: "o2", At: time.Now(), Text: "<iris> me: test this build?", Unread: true, Highlight: true, Live: true})
	classicScreen(a, 112)
	return a, other
}

func TestClassicLayoutFocusKeepsDraftAndDestination(t *testing.T) {
	for _, horizontal := range []bool{false, true} {
		a, other := layoutFixture(t)
		original := a.selected
		a.input.SetText("draft one")
		a.applyBufferLayout(original, other, horizontal, false, 38)
		grid := classicScreen(a, 112)
		if !strings.Contains(grid, "me → libera/#go ❯") || !strings.Contains(grid, "1! oftc / #go") || !strings.Contains(grid, "~founder") {
			t.Fatal(grid)
		}
		x, y, w, h := a.splitChat.GetRect()
		if horizontal && h != 8 || !horizontal && w != 29 {
			t.Fatalf("unexpected second pane %dx%d", w, h)
		}
		panelPress(a, tcell.KeyF4)
		grid = classicScreen(a, 112)
		ax, ay, aw, ah := a.chat.GetRect()
		if ax != x || ay != y || aw != w || ah != h {
			t.Fatalf("pane moved on focus %v to %v", []int{x, y, w, h}, []int{ax, ay, aw, ah})
		}
		if a.selected != other || a.input.GetText() != "" || !strings.Contains(grid, "me → oftc/#go ❯") || !strings.Contains(grid, "✎") {
			t.Fatal(grid)
		}
		a.input.SetText("draft two")
		a.jumpTo(original)
		if a.input.GetText() != "draft one" || a.splitSelection != other {
			t.Fatal("lost original buffer or draft")
		}
		a.dispatch("/focus")
		if a.input.GetText() != "draft two" {
			t.Fatal("lost second draft")
		}
		a.dispatch("/unsplit")
		if a.selected != other || a.splitSelection.n != nil || a.input.GetText() != "draft two" {
			t.Fatal("closing split changed the target")
		}
	}
}

func TestClassicLayoutManagerRoundTrip(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a, other := layoutFixture(t)
	a.persist = true
	a.input.SetText("not stored in config")
	a.dispatch("/split")
	form := a.frontForm()
	if form == nil {
		t.Fatal("missing manager")
	}
	selectSecond := form.GetFormItemByLabel("Second pane ").(*tview.DropDown)
	selectSecond.SetCurrentOption(5)
	if _, label := selectSecond.GetCurrentOption(); label != "oftc / #go" {
		t.Fatal(label)
	}
	form.GetFormItemByLabel("Save as ").(*tview.InputField).SetText("Go networks")
	pressButton(form, "Save")
	if a.splitSelection != other || len(a.bufferLayouts) != 1 || a.splitRatio != 62 || !a.splitHorizontal {
		t.Fatal(a.bufferLayouts)
	}
	path, _ := core.ConfigPath()
	contents, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(contents), "not stored in config") {
		t.Fatal("unexpected saved data", err)
	}
	b, target := layoutFixture(t)
	b.persist = true
	b.loadVisual()
	if len(b.bufferLayouts) != 1 {
		t.Fatal("missing saved layout")
	}
	b.dispatch("/layout")
	form = b.frontForm()
	form.GetFormItemByLabel("Layout ").(*tview.DropDown).SetCurrentOption(1)
	pressButton(form, "Apply")
	if b.splitSelection != target || b.selected.name != "#go" || b.selected.n != b.networks[0] {
		t.Fatal("wrong network")
	}
	b.dispatch("/unsplit")
	b.networks = b.networks[:1]
	b.render()
	b.dispatch("/layout")
	form = b.frontForm()
	form.GetFormItemByLabel("Layout ").(*tview.DropDown).SetCurrentOption(1)
	pressButton(form, "Apply")
	if !b.pages.HasPage("dialog") || b.splitSelection.n != nil {
		t.Fatal("should not substitute a missing buffer")
	}
	pressButton(form, "Remove")
	cfg, err := core.LoadConfig()
	if err != nil || len(cfg.BufferLayouts) != 0 {
		t.Fatal("failed to remove saved view", err)
	}
}

func TestClassicLayoutMouseControls(t *testing.T) {
	a, other := layoutFixture(t)
	click := func(x, y int) { a.chatMouse(tcell.NewEventMouse(x, y, tcell.Button1, 0), tview.MouseLeftDown) }
	grid := classicScreen(a, 112)
	click(strings.Index(strings.Split(grid, "\n")[22], "Layouts"), 22)
	if a.frontForm() == nil {
		t.Fatal("status layout control")
	}
	a.dismiss()
	a.applyBufferLayout(a.selected, other, true, false, 38)
	for _, action := range []string{"Change", "Focus", "×"} {
		grid = classicScreen(a, 112)
		x, y, w, _ := a.chrome.splitTopic.GetRect()
		click(x+w-1-cellWidth(a.splitControls(w))+strings.Index(a.splitControls(w), action), y)
		switch action {
		case "Change":
			if a.frontForm() == nil {
				t.Fatal(grid)
			}
			a.dismiss()
		case "Focus":
			if a.selected != other {
				t.Fatal(grid)
			}
		case "×":
			if a.splitSelection.n != nil {
				t.Fatal(grid)
			}
		}
	}
}
