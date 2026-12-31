package tui

import (
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/core"

	"github.com/rivo/tview"
)

// Script windows are buffers only a script writes to. They live on one hidden
// network of their own, so no code that walks the real networks can find them:
// a script cannot send into a window, and nothing typed in one leaves Irkki.
const globalWindowsID = "__irkki_windows__"

func isWindow(s selection) bool {
	return s.n != nil && s.n.profile.ID == globalWindowsID && s.name != "Server"
}

func windowName(script, title string) string { return script + "/" + title }

// windowSelections lists the open windows in the order they were opened.
func (a *app) windowSelections() []selection {
	var out []selection
	for _, b := range a.windowsNet.state.Buffers {
		if b.Name != "Server" {
			out = append(out, selection{a.windowsNet, b.Name})
		}
	}
	return out
}

func (a *app) renderWindow() {
	n := a.selected.n
	b := n.state.Buffer(a.selected.name)
	v := a.view(a.selected)
	if a.rendered == a.selected {
		v.Row, v.Column = a.chat.GetScrollOffset()
	}
	a.chat.SetTitle(" Irkki / " + tview.Escape(clean(b.Name)) + " · read-only ")
	transcript := a.transcriptText(b, v)
	if a.chatSelection == nil {
		if a.chat.GetText(false) != transcript {
			a.chat.SetText(transcript)
		}
		if v.Hold {
			a.chat.ScrollTo(v.Row, v.Column)
		} else {
			a.chat.ScrollToEnd()
		}
	}
	a.nicks.SetText("")
	a.rendered = a.selected
}

// windowChat refuses to send from a window, and says why.
func (a *app) windowChat() {
	a.message("This window is read-only · pick a channel or query to talk")
}

func (a *app) openWindow(name string) *core.Buffer {
	return a.windowsNet.state.Buffer(name)
}

// dropWindow removes a window. If it is on screen, the view moves back to where
// the user was, or to the first network.
func (a *app) dropWindow(name string) {
	delete(a.studio.buttons, name)
	st := a.windowsNet.state
	fold := st.Roster.Fold(name)
	for i, b := range st.Buffers {
		if st.Roster.Fold(b.Name) == fold && b.Name != "Server" {
			st.Buffers = append(st.Buffers[:i], st.Buffers[i+1:]...)
			break
		}
	}
	delete(a.windowsNet.views, fold)
	if isWindow(a.selected) && st.Roster.Fold(a.selected.name) == fold {
		a.leaveWindow()
		return
	}
	if a.previous.n == a.windowsNet && st.Roster.Fold(a.previous.name) == fold {
		a.previous = selection{}
	}
	a.render()
}

func (a *app) leaveWindow() {
	back := a.previous
	if back.n == nil || isVirtual(back) || back.n.state == nil {
		back = selection{}
		if len(a.networks) > 0 {
			back = selection{a.networks[0], "Server"}
		}
	}
	if back.n == nil {
		a.selected = selection{}
		a.render()
		return
	}
	a.selectBuffer(back)
}

// Windower: the engine calls these from a script's goroutine, so each one only
// queues work for the UI.

func (h scriptHost) WindowOpen(script, title string) {
	a := h.a
	a.scriptPost(func() { a.openWindow(windowName(script, title)); a.render() })
}

func (h scriptHost) WindowPrint(script, title, text string) {
	a := h.a
	a.scriptPost(func() {
		a.openWindow(windowName(script, title)).Add(core.Entry{Text: clean(text), At: time.Now()})
		if a.selected.n == a.windowsNet && a.selected.name == windowName(script, title) {
			a.render()
		}
	})
}

func (h scriptHost) WindowClear(script, title string) {
	a := h.a
	a.scriptPost(func() {
		b := a.openWindow(windowName(script, title))
		b.Entries, b.Lines, b.Unread, b.Highlights = nil, nil, 0, 0
		a.chatCache = nil
		a.render()
	})
}

func (h scriptHost) WindowShow(script, title string) {
	a := h.a
	a.scriptPost(func() { a.selectBuffer(selection{a.windowsNet, a.openWindow(windowName(script, title)).Name}) })
}

func (h scriptHost) WindowClose(script, title string) {
	a := h.a
	a.scriptPost(func() { a.dropWindow(windowName(script, title)) })
}

func (h scriptHost) WindowsClosed(script string) {
	a := h.a
	a.scriptPost(func() {
		for _, s := range a.windowSelections() {
			if strings.HasPrefix(s.name, script+"/") {
				a.dropWindow(s.name)
			}
		}
	})
}
