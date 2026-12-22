//go:build cgo && !ci

package gioui

import (
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
)

func TestFormatPlainKeepsNickBrackets(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.Local)
	got := formatPlain(core.Entry{At: at, Text: "<alice> hi there"}, "")
	if got != "03:04:05 <alice> hi there" {
		t.Errorf("chat: %q", got)
	}
	got = formatPlain(core.Entry{At: at, Text: "* alice waves"}, "")
	if got != "03:04:05 * alice waves" {
		t.Errorf("action: %q", got)
	}
}

func TestRowSelectionAcrossRowsCopiesLines(t *testing.T) {
	a := demoApp(t)
	a.mgr.Lock()
	defer a.mgr.Unlock()
	n := a.networks()[0]
	a.selectBuffer(n, "#irkki")
	_, b := a.currentBuffer()
	v := n.view("#irkki")
	idx := a.visibleEntries(v, b, false)
	if len(idx) < 8 {
		t.Fatalf("demo buffer too short: %d", len(idx))
	}
	hooks := a.rowHooks(v, b, idx)
	s := v.rowSelection()
	for i := range idx { // as drawn last frame: 20px rows
		s.heights[i] = 20
	}
	h := hooks(2)
	h.press(2, false, true)
	h.drag(2, 3*20+5) // pointer over row 5
	if !s.active || s.head != rowKey(b.Entries[idx[5]]) || s.anchor != rowKey(b.Entries[idx[2]]) {
		t.Fatalf("selection: %+v", s)
	}
	h.release()
	got := a.selectedLines()
	lines := strings.Split(got, "\n")
	if len(lines) != 4 {
		t.Fatalf("copied %d lines: %q", len(lines), got)
	}
	for i, l := range lines {
		if want := formatPlain(b.Entries[idx[2+i]], ""); l != want {
			t.Errorf("line %d = %q, want %q", i, l, want)
		}
	}
	// Dragging upwards past the anchor selects the other way round.
	h.press(2, false, true)
	h.drag(2, -2*20+1)
	if a.selectedLines() == got || len(strings.Split(a.selectedLines(), "\n")) != 3 {
		t.Errorf("upward drag: %q", a.selectedLines())
	}
	// Shift+click extends from the anchor, a plain click in a row clears.
	hooks = a.rowHooks(v, b, idx)
	hooks(7).press(7, true, false)
	if n := len(strings.Split(a.selectedLines(), "\n")); n != 6 {
		t.Errorf("shift-click selected %d lines", n)
	}
	hooks = a.rowHooks(v, b, idx)
	hooks(1).press(1, false, false)
	if a.hasRowSelection() || a.selectedLines() != "" {
		t.Error("plain click did not clear")
	}
	// Clicking a row and shift-clicking another selects the range between.
	hooks = a.rowHooks(v, b, idx)
	hooks(3).press(3, false, false)
	hooks = a.rowHooks(v, b, idx)
	hooks(4).press(4, true, false)
	if n := len(strings.Split(a.selectedLines(), "\n")); n != 2 || !a.hasRowSelection() {
		t.Errorf("click+shift-click selected %d lines", n)
	}
	a.clearRowSelection()
	if a.hasRowSelection() {
		t.Error("clear failed")
	}
}
