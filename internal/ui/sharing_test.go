package ui

import (
	"context"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/test"
	"github.com/rnocx/irkki/internal/share"
	"strings"
	"testing"
)

func TestMultilineAndCommandPasteDoesNotEnterComposer(t *testing.T) {
	v := featureView(t)
	v.input.setTextAtEnd("keep my draft")
	for _, text := range []string{"line one\n/quit", "/msg somebody secret", strings.Repeat("x", 600)} {
		clipboard := test.NewClipboard()
		clipboard.SetContent(text)
		v.input.TypedShortcut(&fyne.ShortcutPaste{Clipboard: clipboard})
		if v.input.Text != "keep my draft" {
			t.Fatal("guarded paste entered composer")
		}
		if len(v.history[v.target]) != 0 {
			t.Fatal("guarded paste was sent without a decision")
		}
		if len(v.w.Canvas().Overlays().List()) == 0 {
			t.Fatal("paste review did not open")
		}
	}
}
func TestPlainPasteAndLiteralDraft(t *testing.T) {
	v := featureView(t)
	v.input.setTextAtEnd("hello ")
	clipboard := test.NewClipboard()
	clipboard.SetContent("world")
	v.input.TypedShortcut(&fyne.ShortcutPaste{Clipboard: clipboard})
	if v.input.Text != "hello world" {
		t.Fatal(v.input.Text)
	}
	v.input.setTextAtEnd("")
	v.insertDraft(v.target, "/quit")
	if v.input.Text != "//quit" {
		t.Fatal("pasted command not escaped")
	}
	cmd, err := parseCommand(v.input.Text, v.target)
	if err != nil || cmd.Name != "say" || cmd.Text != "/quit" {
		t.Fatal("literal draft became command")
	}
	v.insertDraft("#go", "kept in original buffer")
	if v.drafts["#go"] != "kept in original buffer" || v.target != "Server" {
		t.Fatal("paste moved to another buffer")
	}
}
func TestTransferDestinationIsBoundToSession(t *testing.T) {
	v := featureView(t)
	gen := v.generation
	if v.canPost("#go", gen) {
		t.Fatal("not joined but allowed")
	}
	serverLine(t, v, ":alex JOIN #go")
	if v.canPost("#go", gen) {
		t.Fatal("missing client allowed")
	}
	v.generation++
	if v.canPost("#go", gen) {
		t.Fatal("stale session allowed")
	}
	if v.canPost("Server", v.generation) {
		t.Fatal("server buffer allowed")
	}
}
func TestShareCommandsAndPreviewBounds(t *testing.T) {
	for _, s := range []string{"/share", "/share /tmp/a file.txt", "/paste", "/paste a\n/quit"} {
		c, e := parseCommand(s, "#go")
		if e != nil || (c.Name != "share" && c.Name != "paste") {
			t.Fatalf("%q %+v %v", s, c, e)
		}
	}
	if _, e := parseCommand("/share bad\nQUIT", "#go"); e == nil {
		t.Fatal("share injection accepted")
	}
	if len([]rune(pastePreview(strings.Repeat("x", 50000)))) > 12100 {
		t.Fatal("preview unbounded")
	}
	if share.LiteralDraft("//hello") != "///hello" {
		t.Fatal("literal slash content lost")
	}
}
func TestDisconnectCancelsTransferJobs(t *testing.T) {
	v := featureView(t)
	ctx, cancel := context.WithCancel(context.Background())
	// Use the real transfer dialog, without starting any network operation.
	popup := dialog.NewInformation("Transfer", "test", v.w)
	v.transfer = &transferJob{cancel: cancel, popup: popup}
	v.disconnect()
	if ctx.Err() == nil || v.transfer != nil {
		t.Fatal("disconnect did not cancel transfer")
	}
}
