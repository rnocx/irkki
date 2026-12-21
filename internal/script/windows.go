package script

import (
	"strings"
	"time"
	"unicode/utf8"

	lua "github.com/yuin/gopher-lua"
)

const (
	maxWindows     = 5  // windows one script may have open
	maxWindowTitle = 40 // characters
	printBurst     = 100
	printPerSecond = 50
)

func validWindowTitle(t string) bool {
	if t == "" || utf8.RuneCountInString(t) > maxWindowTitle || strings.TrimSpace(t) != t {
		return false
	}
	for _, r := range t {
		if r < 0x20 || r == 0x7f || r == '/' {
			return false
		}
	}
	return true
}

// allowLine takes a token for one window line. Windows take far more lines than
// the send limit allows, since a monitor window may fill quickly, but not
// unboundedly.
func (s *Script) allowLine() bool {
	now := time.Now()
	if s.lineTokenT.IsZero() {
		s.lineTokens, s.lineTokenT = printBurst, now
	}
	s.lineTokens += now.Sub(s.lineTokenT).Seconds() * printPerSecond
	s.lineTokenT = now
	if s.lineTokens > printBurst {
		s.lineTokens = printBurst
	}
	if s.lineTokens < 1 {
		return false
	}
	s.lineTokens--
	return true
}

// apiWindow implements irkki.window(title): open (or reuse) a read-only window
// and return a handle with print, clear, show and close, called with a colon:
//
//	local w = irkki.window("urls")
//	w:print("https://example.org")
func (s *Script) apiWindow(L *lua.LState) int {
	title := L.CheckString(1)
	if !validWindowTitle(title) {
		L.ArgError(1, "window title must be 1 to 40 characters, with no slash or control characters")
	}
	w, ok := s.host.(Windower)
	if !ok {
		L.RaiseError("irkki.window is not available in this client")
	}
	if !s.windows[title] {
		if len(s.windows) >= maxWindows {
			L.RaiseError("too many windows (max %d)", maxWindows)
		}
		if s.windows == nil {
			s.windows = map[string]bool{}
		}
		s.windows[title] = true
		w.WindowOpen(s.Header.Name, title)
	}
	h := L.NewTable()
	name := s.Header.Name
	method := func(fn func(L *lua.LState)) *lua.LFunction {
		return L.NewFunction(func(L *lua.LState) int {
			if _, ok := L.Get(1).(*lua.LTable); !ok {
				L.RaiseError("call it as window:method(), with a colon")
			}
			if !s.windows[title] {
				L.RaiseError("window %q is closed", title)
			}
			fn(L)
			return 0
		})
	}
	h.RawSetString("print", method(func(L *lua.LState) {
		text := checkText(L, 2)
		if s.allowLine() {
			w.WindowPrint(name, title, text)
		}
	}))
	h.RawSetString("button", method(func(L *lua.LState) {
		label, command := checkText(L, 2), L.CheckString(3)
		info, ok := s.mgr.Command(command)
		if !ok || info.Script != name || len(label) > 32 || label == "" {
			L.RaiseError("expected a short label and this script's registered /command")
		}
		if host, ok := w.(interface {
			WindowButton(string, string, string, string)
		}); ok {
			host.WindowButton(name, title, label, command)
		}
	}))
	h.RawSetString("clear", method(func(*lua.LState) { w.WindowClear(name, title) }))
	h.RawSetString("show", method(func(*lua.LState) { w.WindowShow(name, title) }))
	h.RawSetString("close", method(func(*lua.LState) {
		delete(s.windows, title)
		w.WindowClose(name, title)
	}))
	L.Push(h)
	return 1
}
