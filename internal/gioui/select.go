//go:build cgo && !ci

package gioui

import (
	"hash/fnv"
	"io"
	"strconv"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/rnocx/irkki/internal/core"
)

// maxSelectables bounds the per-row selection state kept for rows that have
// scrolled away; dropping it only forgets which text was selected.
const maxSelectables = 4000

// rowKey identifies a transcript line across frames, whatever its index.
func rowKey(e core.Entry) string {
	h := fnv.New64a()
	_, _ = h.Write([]byte(e.Text))
	return strconv.FormatInt(stampKey(e), 36) + ":" + strconv.FormatUint(h.Sum64(), 36)
}

// stampKey is the time part of rowKey: a cheap way to rule most lines out
// before hashing their text.
func stampKey(e core.Entry) int64 { return e.At.UnixNano() }

// keyStamp is the stampKey of the line a rowKey names.
func keyStamp(key string) int64 {
	if i := strings.IndexByte(key, ':'); i >= 0 {
		key = key[:i]
	}
	n, _ := strconv.ParseInt(key, 36, 64)
	return n
}

// selectable returns the selection state of one transcript row.
func (a *App) selectable(key string) *widget.Selectable {
	if s, ok := a.selects[key]; ok {
		return s
	}
	if len(a.selects) >= maxSelectables {
		a.selects = map[string]*widget.Selectable{}
	}
	s := new(widget.Selectable)
	s.PaintSelectionWhenUnfocused = true // the message box has the focus
	a.selects[key] = s
	return s
}

// bufferText is the plain transcript of the current buffer, one line each.
func (a *App) bufferText() string {
	_, b := a.currentBuffer()
	if a.onConsole() {
		var out []string
		for _, l := range a.consoleLines() {
			out = append(out, formatPlain(l.Entry, l.Tag))
		}
		return strings.Join(out, "\n")
	}
	if b == nil {
		var out []string
		for _, m := range a.mentions {
			out = append(out, formatPlain(m.entry, m.buffer))
		}
		return strings.Join(out, "\n")
	}
	out := make([]string, 0, len(b.Entries))
	for _, e := range b.Entries {
		out = append(out, formatPlain(e, ""))
	}
	return strings.Join(out, "\n")
}

func formatPlain(e core.Entry, source string) string {
	l := splitEntry(e)
	s := l.Time + " "
	switch {
	case l.Kind == lineChat:
		s += "<" + l.Nick + "> "
	case l.Nick != "":
		s += l.Nick + " "
	}
	body := stripFormatting(l.Body)
	if source != "" {
		body = "[" + source + "] " + body
	}
	return s + body
}

// copyBuffer puts the whole transcript of the buffer on the clipboard.
func (a *App) copyBuffer(gtx layout.Context) {
	gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(a.bufferText()))})
}

// selectedRowText is the text selected inside one row, if any.
func (a *App) selectedRowText() string {
	for _, s := range a.selects {
		if s.SelectionLen() > 0 {
			return s.SelectedText()
		}
	}
	return ""
}

func (a *App) copyRowText(gtx layout.Context) bool {
	text := a.selectedRowText()
	if text == "" {
		return false
	}
	gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(text))})
	return true
}
