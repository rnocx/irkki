//go:build cgo && !ci

package gioui

import (
	"fmt"
	"testing"

	"github.com/rnocx/irkki/internal/relay"
)

func TestOptionWindow(t *testing.T) {
	a := demoApp(t)
	w, _ := a.openOptionWindow("Home relay", "")
	const highlight = 1125
	for i := 0; i <= highlight; i++ {
		name := fmt.Sprintf("plugins.var.python.test.%04d", i)
		if i == highlight {
			name = "weechat.color.chat_highlight"
		}
		o := relay.Option{Name: name, Type: "boolean", Value: true, Default: true,
			Description: "Enable filtering for messages in this buffer."}
		if name == "weechat.color.chat_highlight" {
			o.Type = "string"
			o.Value = "hello"
			o.Default = ""
		}
		w.rows = append(w.rows, relay.OptionRow{Option: o, Draft: o.Text()})
	}
	for _, width := range []int{1100, 640, 420} {
		drawFrame(a, width, 540)
	}
	if len(w.controls) >= len(w.rows) || !w.apply.disabled || w.list.Position.Count >= len(w.rows) {
		t.Fatal("expected a scrollable list with no pending edits")
	}
	w.filter.SetText("chat_highlight")
	drawFrame(a, 900, 640)
	w.controls[highlight].value.SetText("new")
	drawFrame(a, 900, 640)
	if w.apply.disabled || w.rows.Pending() != 1 || w.rows[w.selected].Name != "weechat.color.chat_highlight" {
		t.Fatal("filter or draft not applied")
	}
}
