package tui

import (
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/core"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// drawDialog paints the pages onto a fresh simulation screen and returns the
// cells and their text rows. It never starts the event loop, so it is quick
// and steady.
func drawDialog(t *testing.T, a *app, w, h int) ([]tcell.SimCell, []string) {
	t.Helper()
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	screen.SetSize(w, h)
	a.pages.SetRect(0, 0, w, h)
	a.pages.Draw(screen)
	screen.Show()
	cells, width, height := screen.GetContents()
	rows := make([]string, height)
	for y := 0; y < height; y++ {
		var b strings.Builder
		for x := 0; x < width; x++ {
			if r := cells[y*width+x].Runes; len(r) > 0 {
				b.WriteRune(r[0])
			} else {
				b.WriteByte(' ')
			}
		}
		rows[y] = b.String()
	}
	return cells, rows
}

func contains(rows []string, want string) bool {
	for _, r := range rows {
		if strings.Contains(r, want) {
			return true
		}
	}
	return false
}

func TestSettingsScreenFitsAnEightyByTwentyFourTerminal(t *testing.T) {
	a := newApp()
	t.Cleanup(a.cancel)
	a.settingsCommand("/settings")
	_, rows := drawDialog(t, a, 80, 24)
	for _, want := range []string{"Settings", "Appearance", "Chat", "Layout", "Notifications", "Keyboard shortcuts", "Connections", "File sharing", "History", "Theme", "Esc close"} {
		if !contains(rows, want) {
			t.Fatalf("%q is missing at 80x24:\n%s", want, strings.Join(rows, "\n"))
		}
	}
}

func TestSettingsSectionsOpenTheScreenOnTheRightPage(t *testing.T) {
	a := newApp()
	t.Cleanup(a.cancel)
	for command, label := range map[string]string{"/settings chat": "Color chat nicknames", "/settings layout": "Buffer list width", "/theme": "Import Ghostty theme", "/width": "Nick list width", "/settings history": "Save chat history", "/settings notifications": "Alerts for mentions", "/settings sharing": "PrivateBin server"} {
		if !a.settingsCommand(command) {
			t.Fatalf("%s not handled", command)
		}
		_, rows := drawDialog(t, a, 100, 30)
		if !contains(rows, label) {
			t.Fatalf("%s should show %q:\n%s", command, label, strings.Join(rows, "\n"))
		}
		a.dismiss()
	}
}

func TestClassicSettingsStillOpens(t *testing.T) {
	a := newApp()
	t.Cleanup(a.cancel)
	a.settingsCommand("/settings classic")
	_, rows := drawDialog(t, a, 100, 30)
	if !contains(rows, "Appearance") || contains(rows, "Esc close") {
		t.Fatalf("classic hub not shown:\n%s", strings.Join(rows, "\n"))
	}
}

func TestSettingsChangesApplyAtOnce(t *testing.T) {
	a := newApp()
	t.Cleanup(a.cancel)
	s := a.settingsScreen("layout")
	s.form.GetFormItem(0).(*tview.Checkbox).SetChecked(false)
	if a.showBuffers {
		t.Fatal("buffer list should hide straight away")
	}
	s.form.GetFormItem(2).(*tview.InputField).SetText("31")
	s.commits[2]()
	if a.widths[0] != 31 {
		t.Fatalf("width %d", a.widths[0])
	}
	s.form.GetFormItem(2).(*tview.InputField).SetText("500")
	s.commits[2]()
	if a.widths[0] != 31 || !strings.Contains(s.note, "10 to 60") {
		t.Fatalf("bad width should be refused: width %d note %q", a.widths[0], s.note)
	}

	s = a.settingsScreen("appearance")
	dd := s.form.GetFormItem(0).(*tview.DropDown)
	want := ""
	for i, name := range appearance.Names(appearance.TerminalCatalog(a.visual.Custom)) {
		if want == "" && name != a.visual.Theme {
			dd.SetCurrentOption(i)
			want = name
		}
	}
	if a.visual.Theme != want {
		t.Fatalf("theme %q, want %q", a.visual.Theme, want)
	}
}

func TestSettingsEscStepsBackThenCloses(t *testing.T) {
	a := newApp()
	t.Cleanup(a.cancel)
	s := a.settingsScreen("chat")
	s.enter()
	if !s.form.HasFocus() {
		t.Fatalf("Enter should focus the form, focus is %T", a.ui.GetFocus())
	}
	if s.formKey(tcell.NewEventKey(tcell.KeyEscape, 0, 0)) != nil || !s.list.HasFocus() {
		t.Fatal("Esc in the form should return to the section list")
	}
	if !a.pages.HasPage("dialog") {
		t.Fatal("first Esc must not close the screen")
	}
	s.list.InputHandler()(tcell.NewEventKey(tcell.KeyEscape, 0, 0), func(tview.Primitive) {})
	if a.pages.HasPage("dialog") {
		t.Fatal("Esc on the list should close the screen")
	}
}

func TestEditorsReturnToTheScreenTheyCameFrom(t *testing.T) {
	a := newApp()
	t.Cleanup(a.cancel)
	s := a.settingsScreen("keys")
	s.suspend(a.keybindingDialog)
	_, rows := drawDialog(t, a, 100, 30)
	if !contains(rows, "Keyboard shortcuts") || contains(rows, "Esc close") {
		t.Fatalf("key editor should be showing:\n%s", strings.Join(rows, "\n"))
	}
	a.dismiss()
	_, rows = drawDialog(t, a, 100, 30)
	if !contains(rows, "Edit keyboard shortcuts") {
		t.Fatalf("closing the editor should bring the screen back on Keys:\n%s", strings.Join(rows, "\n"))
	}
	a.dismiss()
	if a.afterDismiss != nil {
		t.Fatal("the return hook must run once")
	}
}

func TestSettingsScreenWritesTheConfigOnceAtClose(t *testing.T) {
	a := newApp()
	t.Cleanup(a.cancel)
	a.persist = true
	s := a.settingsScreen("chat")
	s.form.GetFormItem(1).(*tview.Checkbox).SetChecked(false) // nicklist colors
	cfg, _ := core.LoadConfig()
	if cfg.Theme.Name != "" && !cfg.Theme.ColorNicks {
		t.Fatal("nothing should be written before the screen closes")
	}
	s.close()
	cfg, err := core.LoadConfig()
	if err != nil || cfg.Theme.ColorNicks {
		t.Fatalf("closing should save the change: %+v %v", cfg.Theme, err)
	}
}

// The text of every row must sit on the same background as the space around it.
func TestSettingsScreenRowsShareTheDialogBackground(t *testing.T) {
	for _, themeBackground := range []bool{false, true} {
		a := newApp()
		t.Cleanup(a.cancel)
		a.visual.ThemeBackground = themeBackground
		a.applyVisual()
		a.settingsHub()
		cells, rows := drawDialog(t, a, 100, 30)
		for y, row := range rows {
			if x := strings.Index(row, "Notifications"); x >= 0 {
				text, blank := bgOf(cells[y*100+x]), bgOf(cells[y*100+x+18])
				if text != blank {
					t.Fatalf("themeBackground=%v: row background %v differs from %v", themeBackground, text, blank)
				}
				return
			}
		}
		t.Fatal("Notifications row not drawn")
	}
}

// The empty stretch between the form and the hint must not be a black block.
func TestSettingsScreenHasNoBlackGap(t *testing.T) {
	a := newApp()
	t.Cleanup(a.cancel)
	a.visual.ThemeBackground = true
	a.applyVisual()
	a.settingsScreen("layout")
	cells, rows := drawDialog(t, a, 100, 30)
	for y, row := range rows {
		if x := strings.Index(row, "Notifications"); x >= 0 {
			want := bgOf(cells[y*100+x+18])
			for yy := y + 10; yy < y+14; yy++ {
				if got := bgOf(cells[yy*100+x+30]); got != want {
					t.Fatalf("row %d background %v differs from dialog %v", yy, got, want)
				}
			}
			return
		}
	}
	t.Fatal("Notifications row not drawn")
}
