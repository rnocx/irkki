package tui

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/gdamore/tcell/v2"
)

func jumpFixture(t *testing.T) (*app, *network, *network) {
	t.Helper()
	a, n := workflowFixture(t)
	n.state.Buffer("#a")
	n.state.Buffer("#b")
	m := &network{profile: core.Profile{ID: "m", Name: "Other"}, state: core.NewState("me"), closed: map[string]bool{}}
	m.state.Buffer("#c")
	a.networks = append(a.networks, m)
	a.render()
	return a, n, m
}

func press(a *app, key tcell.Key, r rune, mod tcell.ModMask) {
	a.ui.GetInputCapture()(tcell.NewEventKey(key, r, mod))
}

func TestBuffersAreNumberedInDisplayOrder(t *testing.T) {
	a, n, m := jumpFixture(t)
	want := []selection{{a.mentions, mentionsName}, {n, "Server"}, {n, "#a"}, {n, "#b"}, {m, "Server"}, {m, "#c"}}
	got := a.jumpList()
	if len(got) != len(want) {
		t.Fatalf("got %d buffers: %v", len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("buffer %d = %v, want %v", i+1, got[i], want[i])
		}
	}
}

func TestAltNumberJumpsAndFoldingKeepsNumbers(t *testing.T) {
	a, n, m := jumpFixture(t)
	press(a, tcell.KeyRune, '4', tcell.ModAlt)
	if a.selected != (selection{n, "#b"}) {
		t.Fatalf("Alt+4 selected %v", a.selected)
	}
	a.tree.GetRoot().GetChildren()[1].SetExpanded(false)
	if a.jumpList()[3] != (selection{n, "#b"}) {
		t.Fatal("folding a network renumbered buffers")
	}
	press(a, tcell.KeyRune, '6', tcell.ModAlt)
	if a.selected != (selection{m, "#c"}) {
		t.Fatalf("Alt+7 selected %v", a.selected)
	}
	press(a, tcell.KeyRune, '9', tcell.ModAlt)
	if a.selected != (selection{m, "#c"}) || !strings.Contains(a.status.GetText(true), "No buffer 9") {
		t.Fatal("jumping past the last buffer should report it and stay put", a.status.GetText(true))
	}
	press(a, tcell.KeyRune, '3', 0)
	if a.selected != (selection{m, "#c"}) {
		t.Fatal("a plain digit must not jump")
	}
}

func TestPreviousNextWrapAndLast(t *testing.T) {
	a, _, m := jumpFixture(t)
	a.selectBuffer(selection{a.mentions, mentionsName})
	press(a, tcell.KeyLeft, 0, tcell.ModAlt)
	if a.selected != (selection{m, "#c"}) {
		t.Fatalf("Alt+Left should wrap to the last buffer, got %v", a.selected)
	}
	press(a, tcell.KeyF6, 0, 0)
	if a.selected != (selection{a.mentions, mentionsName}) {
		t.Fatalf("F6 should wrap to the first buffer, got %v", a.selected)
	}
	press(a, tcell.KeyF5, 0, 0)
	press(a, tcell.KeyRune, '/', tcell.ModAlt)
	if a.selected != (selection{a.mentions, mentionsName}) {
		t.Fatalf("Alt+/ should return to the previous buffer, got %v", a.selected)
	}
	press(a, tcell.KeyRune, 'l', tcell.ModAlt)
	if a.selected != (selection{m, "#c"}) {
		t.Fatalf("Alt+L should toggle back, got %v", a.selected)
	}
}

func TestGoCommandAndNumbersToggle(t *testing.T) {
	a, n, m := jumpFixture(t)
	a.send("/go 3")
	if a.selected != (selection{n, "#a"}) {
		t.Fatalf("/go 3 selected %v", a.selected)
	}
	a.send("/go #c")
	if a.selected != (selection{m, "#c"}) {
		t.Fatalf("/go #c selected %v", a.selected)
	}
	a.send("/go")
	if a.selected != (selection{n, "#a"}) {
		t.Fatalf("bare /go selected %v", a.selected)
	}
	a.send("/go nonsense")
	if !strings.Contains(a.status.GetText(true), "No buffer matches") {
		t.Fatal("unmatched name not reported", a.status.GetText(true))
	}
	if a.numberWidth() != 0 {
		t.Fatal("numbers shown by default")
	}
	a.send("/numbers on")
	if !a.visual.ShowNumbers || a.numberWidth() != 2 {
		t.Fatalf("numbers not on: width %d", a.numberWidth())
	}
	a.send("/numbers off")
	if a.visual.ShowNumbers || a.numberWidth() != 0 {
		t.Fatal("numbers not hidden")
	}
	a.send("/numbers")
	if !a.visual.ShowNumbers {
		t.Fatal("bare /numbers should toggle on")
	}
	a.send("/numbers")
	if a.visual.ShowNumbers {
		t.Fatal("bare /numbers should toggle off")
	}
	_ = m
}

// screenRows runs the app on a simulated terminal and returns its rows.
func screenRows(t *testing.T, a *app, draw func()) []string {
	t.Helper()
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	screen.SetSize(80, 20)
	a.ui.SetScreen(screen)
	ready := make(chan struct{})
	var once sync.Once
	a.ui.SetBeforeDrawFunc(func(tcell.Screen) bool { once.Do(func() { close(ready) }); return false })
	go a.ui.Run()
	t.Cleanup(a.ui.Stop)
	select {
	case <-ready:
	case <-time.After(3 * time.Second):
		t.Fatal("terminal did not start")
	}
	a.ui.QueueUpdateDraw(draw)
	time.Sleep(150 * time.Millisecond)
	cells, width, height := screen.GetContents()
	rows := make([]string, height)
	for y := 0; y < height; y++ {
		var b strings.Builder
		for x := 0; x < width; x++ {
			if r := cells[y*width+x].Runes; len(r) > 0 {
				b.WriteRune(r[0])
			}
		}
		rows[y] = b.String()
	}
	return rows
}

func TestNumbersSitInTheLeftColumnBesideTheTreeLines(t *testing.T) {
	a, _, _ := jumpFixture(t)
	rows := screenRows(t, a, func() { a.visual.ShowNumbers = true; a.render() })
	find := func(text string) string {
		for _, row := range rows {
			if strings.Contains(row, text) {
				return row
			}
		}
		t.Fatalf("%q not on screen:\n%s", text, strings.Join(rows, "\n"))
		return ""
	}
	for text, number := range map[string]string{"Mentions": "1", "\u25be Network": "2", "#a": "3", "#b": "4", "Other": "5", "#c": "6"} {
		row := []rune(find(text))
		if string(row[1]) != number {
			t.Errorf("%s: number column holds %q, want %q in %q", text, string(row[1]), number, string(row))
		}
		if row[0] != '│' {
			t.Errorf("%s: border moved: %q", text, string(row[0]))
		}
	}
	if row := find("#a"); !strings.Contains(row, "\u251c\u2500\u2500#a") {
		t.Errorf("tree lines should touch the name, got %q", row)
	}
}

func TestEscThenKeyFallsBackToAlt(t *testing.T) {
	a, n, m := jumpFixture(t)
	press(a, tcell.KeyEscape, 0, 0)
	press(a, tcell.KeyRune, '4', 0)
	if a.selected != (selection{n, "#b"}) {
		t.Fatalf("Esc then 4 selected %v", a.selected)
	}
	press(a, tcell.KeyEscape, 0, 0)
	press(a, tcell.KeyRune, '/', 0)
	if a.selected != (selection{n, "Server"}) {
		t.Fatalf("Esc then / should return to the last buffer, got %v", a.selected)
	}
	a.keys["buffers"] = []string{"Alt+K"}
	press(a, tcell.KeyEscape, 0, 0)
	press(a, tcell.KeyRune, 'k', 0)
	if a.showBuffers {
		t.Fatal("Esc then k should toggle the buffer list")
	}
	// Too slow: the digit is ordinary typing again.
	a.selectBuffer(selection{m, "#c"})
	press(a, tcell.KeyEscape, 0, 0)
	a.escAt = a.escAt.Add(-2 * escWindow)
	press(a, tcell.KeyRune, '1', 0)
	if a.selected != (selection{m, "#c"}) {
		t.Fatal("a digit long after Esc must not jump")
	}
	// Esc then a key that is not a shortcut passes through untouched.
	press(a, tcell.KeyEscape, 0, 0)
	if got := a.escMeta(tcell.NewEventKey(tcell.KeyRune, 'z', 0)); got.Modifiers() != 0 || got.Rune() != 'z' {
		t.Fatal("non-shortcut key was rewritten")
	}
	// Typing a digit with no Esc must still reach the composer.
	if got := a.escMeta(tcell.NewEventKey(tcell.KeyRune, '3', 0)); got.Modifiers() != 0 {
		t.Fatal("digit without Esc was rewritten")
	}
}

func TestNumbersStayAlignedWhenTheListScrolls(t *testing.T) {
	a, n := workflowFixture(t)
	for i := 1; i <= 40; i++ {
		n.state.Buffer("#b" + strconv.Itoa(i))
	}
	a.render()
	rows := screenRows(t, a, func() {
		a.visual.ShowNumbers = true
		a.render()
		a.jumpNumber(42)
	})
	checked := 0
	for _, row := range rows {
		runes := []rune(row)
		if i := strings.Index(row, "──#b"); i > 0 {
			i += len("──")
			var name int
			fmt.Sscanf(string(runes[len([]rune(row[:i])):]), "#b%d", &name)
			got := strings.TrimSpace(string(runes[1:3]))
			if got != strconv.Itoa(name+2) {
				t.Errorf("row %q: number column %q, want %d", row, got, name+2)
			}
			checked++
		}
	}
	if checked < 10 {
		t.Fatalf("only %d numbered rows were visible:\n%s", checked, strings.Join(rows, "\n"))
	}
}

func TestTerminalStrokeMapsMetaToSuper(t *testing.T) {
	s := terminalStroke(tcell.NewEventKey(tcell.KeyRune, 'p', tcell.ModMeta))
	if !s.Super || s.Key != "P" {
		t.Fatalf("expected Super+P, got %+v", s)
	}
}
