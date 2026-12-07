package ui

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
)

// Height is cached per width. A narrower width must still wrap to more lines,
// and going back to the wide width must give the old height.
func TestFormattedTextHeightFollowsWidth(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	text := newFormattedText(strings.Repeat("word ", 40))

	text.Resize(fyne.NewSize(900, 20))
	wide := text.MinSize().Height
	text.Resize(fyne.NewSize(120, 20))
	narrow := text.MinSize().Height
	if narrow <= wide {
		t.Fatalf("narrow height %v should exceed wide height %v", narrow, wide)
	}
	text.Resize(fyne.NewSize(900, 20))
	if again := text.MinSize().Height; again != wide {
		t.Fatalf("height after widening = %v, want %v", again, wide)
	}
	// Same width twice, same answer.
	if repeat := text.MinSize().Height; repeat != wide {
		t.Fatalf("repeated MinSize = %v, want %v", repeat, wide)
	}
}
