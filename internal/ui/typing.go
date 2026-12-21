package ui

import (
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
)

// defaultHint is what the indicator shows when nobody is typing: nothing.
const defaultHint = ""

// Both settings are app-wide, so every network tab agrees. Showing is on by
// default; telling others when we type is opt-in.
func (v *view) showTyping() bool {
	return v.app.Preferences().BoolWithFallback("showTyping", true)
}
func (v *view) sendTyping() bool { return v.app.Preferences().Bool("sendTyping") }

func (v *view) setTypingPrefs(show, send bool) {
	if !send {
		v.emitTyping(v.typingSender.Stop())
	}
	v.app.Preferences().SetBool("showTyping", show)
	v.app.Preferences().SetBool("sendTyping", send)
	v.refreshTyping()
}

func (v *view) typingTracker() *core.Typing {
	if v.typing == nil {
		v.typing = core.NewTyping(v.roster.Fold)
	}
	return v.typing
}

// typingMessage keeps the tracker current. It reports true for a typing
// notification, which is never a chat line.
func (v *view) typingMessage(m irc.Message) bool {
	switch m.Command {
	case "TAGMSG":
		target, nick, state, ok := irc.TypingOf(m)
		if !ok {
			return false
		}
		if v.roster.Same(nick, v.nick) || !v.showTyping() {
			return true
		}
		if v.roster.Same(target, v.nick) {
			target = nick
		}
		v.typingTracker().Set(target, nick, state, time.Now())
		v.refreshTyping()
	case "PRIVMSG", "NOTICE":
		if v.typing != nil && len(m.Params) > 0 {
			target := m.Params[0]
			if v.roster.Same(target, v.nick) {
				target = m.Nick()
			}
			v.typing.Clear(target, m.Nick())
			v.refreshTyping()
		}
	case "PART":
		if v.typing != nil && len(m.Params) > 0 {
			v.typing.Clear(m.Params[0], m.Nick())
			v.refreshTyping()
		}
	case "QUIT", "NICK":
		if v.typing != nil {
			v.typing.ClearNick(m.Nick())
			v.refreshTyping()
		}
	}
	return false
}

// typingLine is who is typing in the current buffer ("" when nobody is).
func (v *view) typingLine(now time.Time) string {
	if v.typing == nil || !v.showTyping() {
		return ""
	}
	return core.TypingText(v.typing.Who(v.target, now))
}

// refreshTyping shows the typing line in place of the composer hint, and keeps
// a clock running while something is waiting to expire.
func (v *view) refreshTyping() {
	if v.typingHint == nil {
		return
	}
	text := defaultHint
	line := v.typingLine(time.Now())
	if line != "" {
		text = line
	}
	if v.typingHint.Text != text {
		v.typingHint.Text = text
		v.typingHint.Refresh()
	}
	if line != "" || v.typingPending() {
		v.typingSchedule()
	}
}

func (v *view) typingPending() bool { return v.typingSender.Pending() }

// typingSchedule arms a one-second timer; it re-arms itself only while there is
// still something to expire or send, so an idle view runs no timer.
func (v *view) typingSchedule() {
	if v.typingTimer != nil {
		return
	}
	v.typingTimer = time.AfterFunc(time.Second, func() {
		fyne.Do(func() {
			v.typingTimer = nil
			v.emitTyping(v.typingSender.Idle(time.Now()))
			v.refreshTyping()
		})
	})
}

// typingBuffer is the target for our own notifications, or "" when this buffer
// or connection can't carry them.
func (v *view) typingBuffer() string {
	if !v.sendTyping() || v.client == nil || !v.ready || !v.client.TypingSupported() {
		return ""
	}
	if v.target == "" || v.target == "Server" {
		return ""
	}
	return v.target
}

// typingChanged runs when the composer text changes.
func (v *view) typingChanged(text string) {
	if v.input.silent {
		return
	}
	v.trackDraft(text)
	buffer := v.typingBuffer()
	if buffer == "" {
		v.emitTyping(v.typingSender.Stop())
		return
	}
	v.emitTyping(v.typingSender.Input(buffer, text, time.Now()))
	v.typingSchedule()
}

func (v *view) emitTyping(actions []core.TypingAction) {
	c := v.client
	if c == nil || len(actions) == 0 {
		return
	}
	// Best effort: a failed typing notification is not worth interrupting anyone.
	go func() {
		for _, a := range actions {
			if c.Typing(a.Buffer, a.State) != nil {
				return
			}
		}
	}()
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

// typingCommand handles /typing [show|send] [on|off].
func (v *view) typingCommand(origin, arg string) {
	show, send := v.showTyping(), v.sendTyping()
	fields := strings.Fields(arg)
	report := func(show, send bool) {
		v.append(origin, "Typing: showing "+onOff(show)+", sending "+onOff(send))
	}
	if len(fields) == 0 {
		support := " · this network: not connected"
		if v.client != nil {
			support = " · this network: message-tags on"
			if !v.client.TypingSupported() {
				support = " · this network: message-tags was not negotiated, so nothing is sent or received (see /cap offered)"
			}
		}
		v.append(origin, "Typing: showing "+onOff(show)+", sending "+onOff(send)+support)
		return
	}
	toggle := ""
	if len(fields) > 1 {
		toggle = fields[1]
	}
	if len(fields) <= 2 {
		switch strings.ToLower(fields[0]) {
		case "show":
			if on, ok := core.ParseToggle(toggle, show); ok {
				v.setTypingPrefs(on, send)
				report(on, send)
				return
			}
		case "send":
			if on, ok := core.ParseToggle(toggle, send); ok {
				v.setTypingPrefs(show, on)
				report(show, on)
				return
			}
		}
	}
	v.append(origin, "Usage: /typing [show|send] [on|off]")
}
