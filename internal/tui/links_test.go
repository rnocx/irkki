package tui

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"strings"
	"testing"
)

func TestTerminalHyperlinksAreClickableAndBounded(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(100, 5)
	view := tview.NewTextView().SetDynamicColors(true).SetText(terminalLinks("before https://example.com/image.png. after", "", ""))
	view.SetRect(0, 0, 100, 5)
	view.Draw(screen)
	_, _, link, _ := screen.GetContent(8, 0)
	if link != link.Url("https://example.com/image.png") {
		t.Fatal("URL not attached to terminal cells")
	}
	for _, x := range []int{0, 36, 38} {
		_, _, style, _ := screen.GetContent(x, 0)
		if style != style.Url("") || style != style.Underline(false) {
			t.Fatal("link style leaked beyond URL", x)
		}
	}
	var visible strings.Builder
	for x := 0; x < 45; x++ {
		r, _, _, _ := screen.GetContent(x, 0)
		visible.WriteRune(r)
	}
	if !strings.Contains(visible.String(), "https://example.com/image.png. after") {
		t.Fatal("URL label changed", visible.String())
	}
}

func TestTerminalLinksEscapeMarkupAndKeepBalancedURL(t *testing.T) {
	raw := "[red] https://example.com/wiki/Thing_(test) javascript:alert(1)"
	got := terminalLinks(raw, "", "")
	if strings.Contains(got, "[::u:javascript:") || !strings.Contains(got, "[red[]") || !strings.Contains(got, "[::u:https://example.com/wiki/Thing_(test)]") {
		t.Fatal(got)
	}
}

func TestLinkAtFindsVisibleURLCell(t *testing.T) {
	text := "visit https://example.com now"
	cells := make([]chatCell, len(text))
	for i, r := range text {
		cells[i] = chatCell{main: r, width: 1}
	}
	a := &app{chatFrame: chatFrame{x: 2, y: 3, w: len(text), h: 1, cells: cells}}
	if got := a.linkAt(2+len("visit ")+5, 3); got != "https://example.com" {
		t.Fatalf("linkAt() = %q", got)
	}
	if got := a.linkAt(2+len("visit")-1, 3); got != "" {
		t.Fatalf("linkAt() matched non-link cell: %q", got)
	}
}

func TestLinksAreColoredAndTheTextAfterThemIsNot(t *testing.T) {
	a, _ := workflowFixture(t)
	got := a.formatted("see https://example.com ok")
	ink := tc(a.palette.Foreground).String()
	blue := a.linkColor(a.palette.Foreground, a.backgroundColor(), false)
	if blue == "" || blue == ink || !strings.Contains(got, "["+blue+":::https://example.com]https://example.com["+ink+":::-] ok") {
		t.Fatal(got)
	}
	// A theme with one color has nothing to set links apart, so they are underlined.
	for i := range a.palette.ANSI {
		a.palette.ANSI[i] = a.palette.Foreground
	}
	a.palette.Accent = a.palette.Foreground
	if got := a.formatted("see https://example.com ok"); !strings.Contains(got, "[::u:https://example.com]https://example.com[::U:-] ok") {
		t.Fatal(got)
	}
}
