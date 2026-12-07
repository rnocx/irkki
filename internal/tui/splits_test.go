package tui

import "testing"

func TestSplitCommandsSwapAndClosePanes(t *testing.T) {
	a, n := workflowFixture(t)
	n.state.Buffer("#a")
	n.state.Buffer("#b")
	a.selectBuffer(selection{n, "#a"})
	if !a.splitCommand("/split #b") || a.splitSelection != (selection{n, "#b"}) {
		t.Fatal("split did not open the requested buffer")
	}
	if !a.splitCommand("/focus") || a.selected != (selection{n, "#b"}) || a.splitSelection != (selection{n, "#a"}) {
		t.Fatal("focus did not swap panes")
	}
	if !a.splitCommand("/unsplit") || a.splitSelection.n != nil {
		t.Fatal("unsplit did not close the secondary pane")
	}
}

func TestFocusMentionsUsesTheGlobalPane(t *testing.T) {
	a, n := workflowFixture(t)
	n.state.Buffer("#a")
	a.selectBuffer(selection{n, "#a"})
	if !a.splitCommand("/focus mentions") || !isMentions(a.selected) {
		t.Fatalf("focus mentions selected %v", a.selected)
	}
}

func TestMentionsSplitCannotBecomeActive(t *testing.T) {
	a, n := workflowFixture(t)
	n.state.Buffer("#a")
	a.selectBuffer(selection{n, "#a"})
	if !a.splitCommand("/split mentions") || !isMentions(a.splitSelection) {
		t.Fatal("mentions split did not open")
	}
	if !a.splitCommand("/focus") || isMentions(a.selected) {
		t.Fatalf("mentions split became active: %v", a.selected)
	}
}

func TestSplitOrientationAndRatio(t *testing.T) {
	a, n := workflowFixture(t)
	n.state.Buffer("#a")
	n.state.Buffer("#b")
	a.selectBuffer(selection{n, "#a"})
	if !a.splitCommand("/split horizontal #b") || !a.splitHorizontal {
		t.Fatal("horizontal split was not selected")
	}
	a.setSplitEdge(0, 40, 0, 0, 0, 0, 0, 100, 0, 100)
	if a.splitRatio != 80 {
		t.Fatalf("split ratio = %d, want clamped physical first-pane share 80", a.splitRatio)
	}
	if !a.splitCommand("/split vertical") || a.splitHorizontal {
		t.Fatal("vertical split was not selected")
	}
}
