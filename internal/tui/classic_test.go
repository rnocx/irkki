package tui

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
)

func TestClassicLayoutSettingRoundTrips(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := newApp()
	defer a.cancel()
	a.persist = true
	a.loadVisual()
	if !a.classic() || !a.showNicks {
		t.Fatal("expected Classic with visible nicklist by default")
	}
	a.visual.CatchUp = true
	a.visual.StatusFields = "destination,activity"
	a.saveVisual()
	b := newApp()
	defer b.cancel()
	b.persist = true
	b.loadVisual()
	if !b.classic() || !b.visual.CatchUp || b.visual.StatusFields != "destination,activity" {
		t.Fatal("classic layout was not restored")
	}
	b.setClassic(false)
	b.saveVisual()
	c := newApp()
	defer c.cancel()
	c.loadVisual()
	if c.classic() {
		t.Fatal("classic layout was not cleared")
	}
}

func TestClassicChromeHasNoBordersAndTogglesBack(t *testing.T) {
	a := renderFixture(t)
	a.setClassic(false)
	// The first render marks the open buffer read; settle that before comparing.
	renderTo(a, 120, 36).Fini()
	off := screenGrid(renderTo(a, 120, 36))
	if !strings.Contains(off, "┌") || !strings.Contains(off, "Networks") {
		t.Fatal("normal layout should keep its bordered panes")
	}
	a.setClassic(true)
	on := screenGrid(renderTo(a, 120, 36))
	for _, glyph := range []string{"┌", "┐", "└─────", "Networks", " Users "} {
		if strings.Contains(on, glyph) {
			t.Fatalf("classic layout still draws %q", glyph)
		}
	}
	if !strings.Contains(on, "│") {
		t.Fatal("classic layout has no pane separators")
	}
	first := strings.SplitN(on, "\n", 2)[0]
	if !strings.Contains(first, "#go  Irkki:") {
		t.Fatalf("title bar missing from the first row: %q", first)
	}
	a.setClassic(false)
	if again := screenGrid(renderTo(a, 120, 36)); again != off {
		t.Fatal("turning classic off did not restore the normal layout")
	}
	a.setClassic(true)
	if screenGrid(renderTo(a, 120, 36)) != on {
		t.Fatal("turning classic back on did not reproduce the classic layout")
	}
}

func TestClassicTreeClickSelectsBufferWithoutBorders(t *testing.T) {
	a := renderFixture(t)
	a.setClassic(true)
	s := renderTo(a, 120, 36)
	defer s.Fini()
	// Row 3 of the buffer list (no border, so rows start at y=0) is #linux.
	e := tcell.NewEventMouse(2, 3, tcell.Button1, 0)
	if !a.treeMouse(e, tview.MouseLeftDown) {
		t.Fatal("click inside the borderless tree was ignored")
	}
	if a.selected.name != "#linux" {
		t.Fatalf("selected %q, want #linux", a.selected.name)
	}
}

func TestClassicSplitKeepsBothPanesTitled(t *testing.T) {
	for _, horizontal := range []bool{false, true} {
		a := renderFixture(t)
		a.setClassic(true)
		a.splitSelection = selection{a.networks[0], "#linux"}
		a.splitHorizontal = horizontal
		a.splitRatio = 50
		a.relayout()
		s := renderTo(a, 120, 36)
		grid := screenGrid(s)
		s.Fini()
		if strings.Contains(grid, "┌") {
			t.Fatalf("horizontal=%v: split pane kept a border", horizontal)
		}
		if strings.Count(grid, "#linux") < 2 {
			t.Fatalf("horizontal=%v: split pane has no title bar\n%s", horizontal, grid)
		}
	}
}

// A running app has no layout when it first renders, so text wrapped by the
// classic layout is redone once the real width is known. The re-render must
// not be queued from the event loop itself, which would deadlock it.
func TestClassicRunningAppRewrapsAfterFirstFrame(t *testing.T) {
	a := renderFixture(t)
	a.setClassic(true)
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	s.SetSize(140, 36)
	a.ui.SetScreen(s)
	done := make(chan error, 1)
	go func() { done <- a.ui.Run() }()
	t.Cleanup(func() {
		a.ui.QueueUpdateDraw(a.shutdown)
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("shutdown failed")
		}
	})
	var widths [2]int
	for until := time.Now().Add(3 * time.Second); time.Now().Before(until); time.Sleep(20 * time.Millisecond) {
		a.ui.QueueUpdate(func() { widths = a.wrapWidths })
		if widths[0] > 0 {
			break
		}
	}
	if widths[0] == 0 {
		t.Fatal("the first frame never recorded the chat width")
	}
	var text string
	a.ui.QueueUpdate(func() { text = a.chat.GetText(true) })
	if !strings.Contains(text, " │ ") {
		t.Fatalf("classic rows missing from the running app: %q", text)
	}
}

func TestClassicDetectsViewResizes(t *testing.T) {
	a := renderFixture(t)
	a.setClassic(true)
	renderTo(a, 120, 36).Fini()
	if !a.viewsResized() {
		t.Fatal("first frame should ask for a re-render")
	}
	if a.viewsResized() {
		t.Fatal("unchanged width asked again")
	}
	renderTo(a, 70, 24).Fini()
	if !a.viewsResized() {
		t.Fatal("a narrower terminal was not detected")
	}
	a.setClassic(false)
	renderTo(a, 100, 24).Fini()
	if a.viewsResized() {
		t.Fatal("the normal layout wraps in the text view and must not re-render")
	}
}

func chatColumnRows(grid string, width int) []string {
	var rows []string
	for _, line := range strings.Split(grid, "\n") {
		if r := []rune(line); len(r) >= width {
			rows = append(rows, string(r[:width]))
		} else {
			rows = append(rows, line)
		}
	}
	return rows
}

func TestClassicBufferListIsFlatAndNumbersMatchJumping(t *testing.T) {
	a := renderFixture(t)
	a.setClassic(true)
	s := renderTo(a, 120, 36)
	defer s.Fini()
	left := chatColumnRows(screenGrid(s), 19)
	for _, glyph := range []string{"▾", "▸", "├", "└", "·", "connected"} {
		for _, row := range left[:8] {
			if strings.Contains(row, glyph) {
				t.Fatalf("buffer list still shows %q: %q", glyph, row)
			}
		}
	}
	list := a.jumpList()
	if len(list) != 7 {
		t.Fatalf("jump list has %d buffers", len(list))
	}
	for i, sel := range list {
		row := strings.TrimSpace(left[i])
		want := strconv.Itoa(i+1) + " "
		if !strings.HasPrefix(row, want) {
			t.Fatalf("row %d is %q, want it numbered %q", i, row, want)
		}
		name := sel.n.bufferLabel(sel.name)
		if sel.name == "Server" {
			name = sel.n.displayName()
		}
		if isMentions(sel) {
			name = "Mentions"
		}
		if !strings.Contains(row, name) {
			t.Fatalf("row %q should open %q (jump %d)", row, name, i+1)
		}
	}
	if strings.Contains(left[1], "(") {
		t.Fatalf("the network row repeats its buffers' counts: %q", left[1])
	}
}

func TestClassicNicklistIsFlatWithAttachedRanks(t *testing.T) {
	a := renderFixture(t)
	a.setClassic(true)
	s := renderTo(a, 120, 36)
	defer s.Fini()
	grid := screenGrid(s)
	for _, heading := range []string{"OWNERS", "OPERATORS", "VOICED (", "USERS ("} {
		if strings.Contains(grid, heading) {
			t.Fatalf("flat nicklist still has the %q heading", heading)
		}
	}
	for _, nick := range []string{"~founder", "&admin", "@ronny", "%halfop", "+voiced"} {
		if !strings.Contains(grid, nick) {
			t.Fatalf("nicklist is missing %q\n%s", nick, grid)
		}
	}
}

func TestFlattenTreeKeepsOrderAndDropsGlyphs(t *testing.T) {
	root := tview.NewTreeNode("root")
	net := tview.NewTreeNode(glyphOpen + " net")
	group := tview.NewTreeNode(glyphClosed + " group").SetExpanded(false)
	room := tview.NewTreeNode("#room")
	other := tview.NewTreeNode("#other")
	group.AddChild(room)
	net.AddChild(group).AddChild(other)
	root.AddChild(net)
	before := []string{}
	root.Walk(func(n, _ *tview.TreeNode) bool { before = append(before, n.GetText()); return true })
	flattenTree(root)
	after := []string{}
	for _, c := range root.GetChildren() {
		after = append(after, c.GetText())
		if len(c.GetChildren()) != 0 || !c.IsExpanded() {
			t.Fatalf("%q is not a plain leaf", c.GetText())
		}
	}
	want := []string{"net", "group", "#room", "#other"}
	if strings.Join(after, "|") != strings.Join(want, "|") {
		t.Fatalf("flat rows %v, want %v (tree was %v)", after, want, before)
	}
}

func TestClassicInfobarListsActivityByJumpNumber(t *testing.T) {
	a := renderFixture(t)
	a.setClassic(true)
	renderTo(a, 120, 36).Fini()
	got := a.infoLine()
	if got != "09:10  [3 libera/#go]" || !strings.Contains(a.activityText(), "5! alice") {
		t.Fatalf("infobar = %q", got)
	}
	// Every number it lists must open a buffer that really has activity.
	list := a.jumpList()
	for _, item := range a.activity() {
		s := list[item.number-1]
		if isMentions(s) {
			continue
		}
		if b := s.n.state.Buffer(s.name); b.Unread == 0 {
			t.Fatalf("Act lists %d (%s) which has nothing unread", item.number, s.name)
		}
	}
	// Reading the buffer clears it from the list.
	a.jumpNumber(4)
	renderTo(a, 120, 36).Fini()
	if got := a.infoLine(); strings.Contains(a.activityText(), "4 ") || !strings.Contains(got, "[4 libera/#linux]") {
		t.Fatalf("after jumping to 4: %q", got)
	}
}

func TestClassicInfobarShowsNoActivityWhenQuietAndEscapesBrackets(t *testing.T) {
	a, n := workflowFixture(t)
	a.setClassic(true)
	n.state.Nick = "me[x]"
	if got := a.activityText(); got != "" {
		t.Fatalf("no activity but %q", got)
	}
	a.updatePrompt()
	if got := a.input.GetLabel(); !strings.Contains(got, "[x[]") {
		t.Fatalf("a bracket in a nick must be escaped for the markup: %q", got)
	}
}

func TestClassicBottomRowsAreInfobarAndInput(t *testing.T) {
	a := renderFixture(t)
	a.setClassic(true)
	a.message("Saved")
	s := renderTo(a, 120, 36)
	defer s.Fini()
	rows := strings.Split(strings.TrimRight(screenGrid(s), "\n"), "\n")
	n := len(rows)
	if !strings.Contains(rows[n-2], "[3 libera/#go]") {
		t.Fatalf("infobar missing: %q", rows[n-2])
	}
	if !strings.HasPrefix(rows[n-1], "me ❯ ") || strings.Contains(rows[n-1], ">") || strings.ContainsAny(rows[n-1], "║╔╚") {
		t.Fatalf("input should be an unboxed %q prompt: %q", "me ❯ ", rows[n-1])
	}
	a.setClassic(false)
	s2 := renderTo(a, 120, 36)
	defer s2.Fini()
	if grid := screenGrid(s2); !strings.Contains(grid, "╔") || !strings.Contains(grid, "[me] >") {
		t.Fatal("turning classic off should bring back the boxed input")
	}
}

func TestClassicInfobarShowsTypingAndMessages(t *testing.T) {
	a := &app{}
	a.status = tview.NewTextView()
	if got := a.statusFollow(); got != "" {
		t.Errorf("idle = %q", got)
	}
	a.status.SetText("bob is typing…")
	a.typingShown = true
	if got := a.statusFollow(); got != "bob is typing…" {
		t.Errorf("typing = %q", got)
	}
	a.typingShown = false
	a.message("Not connected")
	if got := a.statusFollow(); got != "Not connected" {
		t.Errorf("message = %q", got)
	}
	a.statusAt = time.Now().Add(-time.Minute)
	if got := a.statusFollow(); got != "" {
		t.Errorf("old message still shown: %q", got)
	}
}

func TestInfobarFollowTextSitsRightAfterTheTitle(t *testing.T) {
	a := &app{}
	bar := a.newTitleBar(func() string { return tview.Escape("[12:00] [me] [1:net/#go]") }, func() string { return "bob is typing…" })
	scr := tcell.NewSimulationScreen("")
	if err := scr.Init(); err != nil {
		t.Fatal(err)
	}
	defer scr.Fini()
	scr.SetSize(80, 1)
	bar.SetRect(0, 0, 80, 1)
	bar.Draw(scr)
	scr.Show()
	cells, w, _ := scr.GetContents()
	var row []rune
	for _, c := range cells[:w] {
		if len(c.Runes) > 0 {
			row = append(row, c.Runes[0])
		}
	}
	if got := strings.TrimRight(string(row), " "); got != " [12:00] [me] [1:net/#go]  bob is typing…" {
		t.Errorf("bar = %q", got)
	}
}

func TestClassicNetworkRowsOfAGroupedBackendStandOutFromChannels(t *testing.T) {
	a, n := workflowFixture(t)
	n.profile.Backend = "injected-api"
	n.profile.AccountName = "alice"
	n.ids = map[relay.ID]string{}
	n.remote = map[string]relay.ID{}
	n.groups = map[string]relay.Group{}
	for j, target := range []string{"@status", "#dev"} {
		kind := "channel"
		if j == 0 {
			kind = "server"
		}
		a.relayBuffer(n, relay.Buffer{ID: relay.ID(j + 1), Name: "injected.libera-id." + target, Local: map[string]string{"server": "Libera", "server_id": "libera-id", "channel": target, "type": kind}, Lines: []relay.Line{{ID: relay.ID(j + 1), Date: "2026-11-10T10:12:13Z", Prefix: "bob", Message: "hi", Displayed: true, Tags: []string{"nick_bob"}}}})
	}
	a.setClassic(true)
	a.render()
	fg := func(node *tview.TreeNode) tcell.Color { c, _, _ := node.GetTextStyle().Decompose(); return c }
	var network, channel *tview.TreeNode
	for _, row := range a.tree.GetRoot().GetChildren() {
		switch ref := row.GetReference().(type) {
		case bufferGroup:
			network = row
		case selection:
			if ref.name != "Server" && !isMentions(ref) && !isScripts(ref) {
				channel = row
			}
		}
	}
	if network == nil || channel == nil {
		t.Fatalf("rows missing: network=%v channel=%v", network != nil, channel != nil)
	}
	if fg(network) != a.accentColor() {
		t.Errorf("network row color = %v, want the accent %v", fg(network), a.accentColor())
	}
	if _, _, attrs := network.GetTextStyle().Decompose(); attrs&tcell.AttrBold == 0 {
		t.Error("network row is not bold")
	}
	if _, _, attrs := channel.GetTextStyle().Decompose(); attrs&tcell.AttrBold != 0 {
		t.Error("channel row is bold")
	}
	if fg(network) == fg(channel) {
		t.Errorf("network and channel rows share the color %v", fg(network))
	}
}

func TestTerminalThemeLeavesTheBackgroundToTheTerminal(t *testing.T) {
	a := renderFixture(t)
	a.visual.ThemeBackground = true
	a.visual.Theme = "Dracula"
	if a.backgroundColor() == tcell.ColorDefault {
		t.Fatal("an ordinary theme paints its own background")
	}
	a.visual.Theme = appearance.TerminalTheme
	if a.backgroundColor() != tcell.ColorDefault {
		t.Error("the terminal theme must not paint a background")
	}
	a.applyVisual()
	if got := a.palette.Name; got != appearance.TerminalTheme {
		t.Errorf("palette = %q", got)
	}
}

func TestClassicChannelHeaderTogglesNicklist(t *testing.T) {
	a := renderFixture(t)
	for _, open := range []bool{true, false, true} {
		screen := renderTo(a, 112, 24)
		grid := screenGrid(screen)
		screen.Fini()
		x, y, w, _ := a.chrome.topic.GetRect()
		if !strings.Contains(grid, "8 nicks") || strings.Contains(grid, "~founder") != open {
			t.Fatalf("unexpected nicklist (open=%v): %s", open, grid)
		}
		if open && w != 75 || !open && w != 92 {
			t.Fatalf("chat width %d", w)
		}
		e := tcell.NewEventMouse(x+w-3, y, tcell.Button1, 0)
		a.chatMouse(e, tview.MouseLeftDown)
	}
}

func TestClassicEventBurstsPreserveReadBoundary(t *testing.T) {
	a := newApp()
	defer a.cancel()
	entries := []core.Entry{
		{ID: "1", Kind: core.EventJoin}, {ID: "2", Kind: core.EventQuit}, {ID: "3", Kind: core.EventJoin},
	}
	folded := a.displayEntries(entries, "", false)
	if len(folded) != 1 || folded[0].Text != "+ 2 joins, 1 quit" || entries[0].Kind != core.EventJoin {
		t.Fatalf("unexpected event summary: %+v", folded)
	}
	if len(a.displayEntries(entries, "2", false)) != 3 {
		t.Fatal("folded over unread divider")
	}
	a.visual.ExpandEvents = true
	if len(a.displayEntries(entries, "", false)) != 3 {
		t.Fatal("could not expand events")
	}
}
