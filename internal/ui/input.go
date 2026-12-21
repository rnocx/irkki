package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
	complete "github.com/rnocx/irkki/internal/completion"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
)

// chatEntry extends Fyne's entry so editing, clipboard and selection retain their
// native behavior; only completion and history keys are intercepted.
type chatEntry struct {
	widget.Entry
	complete     func()
	completeBack func()
	shift        bool
	history      func(int)
	escape       func()
	shortcut     func(fyne.Shortcut) bool
	paste        func(string) bool
	silent       bool // text set by Irkki, not typed: OnChanged handlers should ignore it
}

func newChatEntry() *chatEntry        { e := &chatEntry{}; e.ExtendBaseWidget(e); return e }
func (e *chatEntry) AcceptsTab() bool { return !e.Disabled() && e.complete != nil }
func (e *chatEntry) TypedKey(k *fyne.KeyEvent) {
	if e.Disabled() {
		return
	}
	switch k.Name {
	case fyne.KeyEscape:
		if e.escape != nil {
			e.escape()
			return
		}
	case fyne.KeyF7, fyne.KeyF8, fyne.KeyF9:
		if e.shortcut != nil && e.shortcut(&desktop.CustomShortcut{KeyName: k.Name}) {
			return
		}
	case fyne.KeyTab:
		if e.complete != nil {
			if e.shift && e.completeBack != nil {
				e.completeBack()
				return
			}
			e.complete()
			return
		}
	case fyne.KeyUp:
		if e.history != nil {
			e.history(-1)
			return
		}
	case fyne.KeyDown:
		if e.history != nil {
			e.history(1)
			return
		}
	}
	e.Entry.TypedKey(k)
}
func (e *chatEntry) TypedShortcut(s fyne.Shortcut) {
	if p, ok := s.(*fyne.ShortcutPaste); ok && e.paste != nil && p.Clipboard != nil {
		if e.paste(p.Clipboard.Content()) {
			return
		}
	}
	if e.shortcut != nil && e.shortcut(s) {
		return
	}
	e.Entry.TypedShortcut(s)
}
func (e *chatEntry) setTextAtEnd(text string) {
	e.silent = true
	e.SetText(text)
	e.silent = false
	e.CursorRow = 0
	e.CursorColumn = len([]rune(text))
	e.Refresh()
}

type completion = complete.State

var commandNames = complete.CommandsFor(false)
var emojiWords = complete.Emoji

func completionCandidates(prefix string, nicks, channels []string) []string {
	return complete.Candidates(prefix, nicks, channels, commandNames)
}
func (v *view) completeInput() { v.completeDirection(false) }
func (v *view) completeDirection(back bool) {
	e := v.input
	text, cursor := e.Text, e.CursorColumn
	apply := func(state *completion) {
		if state == nil {
			return
		}
		v.completion = state
		value, pos := state.Apply()
		e.SetText(value)
		e.CursorColumn = pos
		e.Refresh()
	}
	if filled, ok := complete.TopicFill(text, cursor, plainIRC(v.topics[v.canonical(v.target)])); ok && isChannel(v.target) {
		v.completion = nil
		e.setTextAtEnd(filled)
		return
	}
	if v.completion.Cycle(text, cursor, back) {
		apply(v.completion)
		return
	}
	v.completion = nil
	local := func() {
		nicks := []string{}
		for _, m := range v.members {
			nicks = append(nicks, m.Nick)
		}
		apply(complete.Begin(text, cursor, nicks, v.channels, v.completionCommands()))
	}
	remote, ok := v.client.(*relayCommands)
	if !ok || core.IsInjectedBackend(v.profile.Backend) || (v.relayOwner != nil && core.IsInjectedBackend(v.relayOwner.profile.Backend)) {
		local()
		return
	}
	b, ok := remote.buffer(v.target)
	if !ok {
		local()
		return
	}
	if v.completionBusy {
		return
	}
	v.completionBusy = true
	v.completionRequest++
	request := v.completionRequest
	origin, generation, session := v.target, v.generation, remote.session
	go func() {
		state, err := relay.Complete(session, b.ID, text, cursor)
		fyne.Do(func() {
			if request != v.completionRequest {
				return
			}
			v.completionBusy = false
			if !v.isForegroundView() || v.target != origin || v.generation != generation || v.client != remote || e.Text != text || e.CursorColumn != cursor {
				return
			}
			if err != nil || state == nil {
				local()
				return
			}
			apply(state)
		})
	}()
}
func (e *chatEntry) KeyDown(k *fyne.KeyEvent) {
	if k.Name == desktop.KeyShiftLeft || k.Name == desktop.KeyShiftRight {
		e.shift = true
	}
	e.Entry.KeyDown(k)
}
func (e *chatEntry) KeyUp(k *fyne.KeyEvent) {
	if k.Name == desktop.KeyShiftLeft || k.Name == desktop.KeyShiftRight {
		e.shift = false
	}
	e.Entry.KeyUp(k)
}
func (v *view) cycleHistory(delta int) {
	items := v.inputHistory[v.target]
	if len(items) == 0 {
		return
	}
	if v.historyIndex == -1 {
		if delta > 0 {
			return
		}
		v.historyScratch = v.input.Text
		v.historyIndex = len(items)
	}
	next := v.historyIndex + delta
	if next < 0 {
		next = 0
	}
	if next >= len(items) {
		v.historyIndex = -1
		v.input.setTextAtEnd(v.historyScratch)
		return
	}
	v.historyIndex = next
	v.input.setTextAtEnd(items[next])
	v.completion = nil
}
func (v *view) recordInput(target, text string) {
	items := v.inputHistory[target]
	if len(items) == 0 || items[len(items)-1] != text {
		items = append(items, text)
	}
	if len(items) > 100 {
		items = items[len(items)-100:]
	}
	v.inputHistory[target] = items
	if target == v.target {
		v.historyIndex = -1
		v.completion = nil
	}
}
