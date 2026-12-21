package ui

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	"github.com/rnocx/irkki/internal/scripthost"
)

// Script windows: read-only panes a script writes to. They sit in the network
// list under Scripts, belong to no network, and have no way to send.

const (
	windowPrefix = "window:"
	windowLimit  = 1000 // lines kept per window
)

type scriptWindow struct {
	key, script, title string
	action, command    string
	lines              []string
	body               *widget.List
	host               *view // the network whose chat area holds the body
}

func windowKey(script, title string) string { return script + "/" + title }

func isWindowPane(kind string) bool { return strings.HasPrefix(kind, windowPrefix) }

func (s *workspace) windowByKey(key string) *scriptWindow {
	for _, w := range s.scripting.windows {
		if w.key == key {
			return w
		}
	}
	return nil
}

func (s *workspace) windowForPane(kind string) *scriptWindow {
	return s.windowByKey(strings.TrimPrefix(kind, windowPrefix))
}

// windowLabel is what the network list and header show for a window pane.
func (s *workspace) windowLabel(kind string) string {
	if w := s.windowForPane(kind); w != nil {
		return w.title + " · " + w.script
	}
	return "Window"
}

func (s *workspace) openWindow(script, title string) *scriptWindow {
	key := windowKey(script, title)
	if w := s.windowByKey(key); w != nil {
		return w
	}
	w := &scriptWindow{key: key, script: script, title: title}
	w.body = widget.NewList(func() int { return len(w.lines) }, func() fyne.CanvasObject {
		l := widget.NewLabel("")
		l.Truncation = fyne.TextTruncateEllipsis
		return l
	}, func(i widget.ListItemID, o fyne.CanvasObject) {
		if i < len(w.lines) {
			o.(*widget.Label).SetText(w.lines[i])
		}
	})
	w.body.HideSeparators = true
	s.scripting.windows = append(s.scripting.windows, w)
	s.refreshTree()
	return w
}

// dropWindow removes a window. If it is on screen the chat area goes back to
// the buffer it covered.
func (s *workspace) dropWindow(key string) {
	sc := &s.scripting
	for i, w := range sc.windows {
		if w.key != key {
			continue
		}
		if s.pane == windowPrefix+key {
			s.closePane()
		}
		sc.windows = append(sc.windows[:i], sc.windows[i+1:]...)
		break
	}
	s.refreshTree()
}

func (s *workspace) printWindow(w *scriptWindow, text string) {
	w.lines = append(w.lines, text)
	if len(w.lines) > windowLimit {
		w.lines = w.lines[len(w.lines)-windowLimit:]
	}
	if s.pane == windowPrefix+w.key {
		w.body.Refresh()
		w.body.ScrollToBottom()
	}
}

// Windower: the engine calls these from a script's goroutine, so each hops to
// the UI thread without waiting for it.

func (h scriptHost) WindowOpen(script, title string) {
	s := h.s
	fyne.Do(func() { s.openWindow(script, title) })
}

func (h scriptHost) WindowPrint(script, title, text string) {
	s := h.s
	fyne.Do(func() { s.printWindow(s.openWindow(script, title), scripthost.Clean(text)) })
}

func (h scriptHost) WindowClear(script, title string) {
	s := h.s
	fyne.Do(func() {
		w := s.openWindow(script, title)
		w.lines = nil
		w.body.Refresh()
	})
}

func (h scriptHost) WindowShow(script, title string) {
	s := h.s
	fyne.Do(func() { s.openPane(windowPrefix + s.openWindow(script, title).key) })
}

func (h scriptHost) WindowClose(script, title string) {
	s := h.s
	fyne.Do(func() { s.dropWindow(windowKey(script, title)) })
}

func (h scriptHost) WindowsClosed(script string) {
	s := h.s
	fyne.Do(func() {
		for _, w := range append([]*scriptWindow(nil), s.scripting.windows...) {
			if w.script == script {
				s.dropWindow(w.key)
			}
		}
	})
}

// windowMenu is the right-click menu of a window row.
func (s *workspace) windowMenu(kind string, pos fyne.Position) {
	w := s.windowForPane(kind)
	if w == nil || s.w == nil {
		return
	}
	menu := fyne.NewMenu("", fyne.NewMenuItem("Close window", func() { s.dropWindow(w.key) }))
	widget.ShowPopUpMenuAtPosition(menu, s.w.Canvas(), pos)
}
