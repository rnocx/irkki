package core

import (
	"sort"
	"strconv"
	"strings"
	"time"
)

// How long a typing notification stays visible without a refresh, and how often
// we repeat our own. These follow the IRCv3 typing specification.
const (
	activeFor     = 6 * time.Second
	pausedFor     = 30 * time.Second
	resendEvery   = 3 * time.Second
	pauseAfter    = 5 * time.Second
	typingMaxName = 3
)

type typist struct {
	nick    string
	state   string
	expires time.Time
}

// Typing tracks who is typing in each buffer. It is not safe for concurrent
// use: callers keep it on the UI goroutine.
type Typing struct {
	fold func(string) string
	by   map[string]map[string]typist
}

// NewTyping makes a tracker; fold normalizes buffer and nick names.
func NewTyping(fold func(string) string) *Typing {
	if fold == nil {
		fold = strings.ToLower
	}
	return &Typing{fold: fold, by: map[string]map[string]typist{}}
}

// Set records a notification: "active" and "paused" expire on their own, "done"
// clears the nick.
func (t *Typing) Set(buffer, nick, state string, now time.Time) {
	if nick == "" {
		return
	}
	b, n := t.fold(buffer), t.fold(nick)
	switch state {
	case "active":
		t.put(b, n, typist{nick, state, now.Add(activeFor)})
	case "paused":
		t.put(b, n, typist{nick, state, now.Add(pausedFor)})
	default:
		t.Clear(buffer, nick)
	}
}

func (t *Typing) put(b, n string, v typist) {
	if t.by[b] == nil {
		t.by[b] = map[string]typist{}
	}
	t.by[b][n] = v
}

// Clear forgets one nick in a buffer, e.g. because they just spoke.
func (t *Typing) Clear(buffer, nick string) {
	b := t.fold(buffer)
	delete(t.by[b], t.fold(nick))
	if len(t.by[b]) == 0 {
		delete(t.by, b)
	}
}

// ClearNick forgets a nick everywhere (quit, nick change).
func (t *Typing) ClearNick(nick string) {
	for b := range t.by {
		t.Clear(b, nick)
	}
}

// ClearBuffer forgets a whole buffer.
func (t *Typing) ClearBuffer(buffer string) { delete(t.by, t.fold(buffer)) }

// Who lists the nicks currently typing in a buffer, expired ones dropped.
// Names keep the case they arrived with.
func (t *Typing) Who(buffer string, now time.Time) []string {
	b := t.fold(buffer)
	var out []string
	for n, v := range t.by[b] {
		if now.After(v.expires) {
			delete(t.by[b], n)
			continue
		}
		out = append(out, v.nick)
	}
	if len(t.by[b]) == 0 {
		delete(t.by, b)
	}
	sort.Slice(out, func(i, j int) bool { return t.fold(out[i]) < t.fold(out[j]) })
	return out
}

// Any reports whether anyone is typing in the buffer.
func (t *Typing) Any(buffer string, now time.Time) bool { return len(t.Who(buffer, now)) > 0 }

// TypingText renders "alice is typing…", "alice and bob are typing…" and so on.
func TypingText(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0] + " is typing…"
	case 2:
		return names[0] + " and " + names[1] + " are typing…"
	case typingMaxName:
		return names[0] + ", " + names[1] + " and " + names[2] + " are typing…"
	}
	return strconv.Itoa(len(names)) + " people are typing…"
}

// TypingAction is a notification to send: State for Buffer.
type TypingAction struct{ Buffer, State string }

// TypingSender decides when our own typing notifications go out. Feed it every
// change of the composer text with Input, call Idle on a timer, and call Sent
// when a message leaves. Nothing is sent for empty text or slash commands.
type TypingSender struct {
	buffer   string
	state    string // "", "active" or "paused"
	lastSent time.Time
	lastKey  time.Time
}

// TypingEligible reports whether composer text counts as a chat message being
// written. Slash commands don't, but "//text" (a literal slash) does.
func TypingEligible(text string) bool {
	if strings.TrimSpace(text) == "" {
		return false
	}
	return !strings.HasPrefix(text, "/") || strings.HasPrefix(text, "//")
}

// Input reports what to send after the composer text changed in a buffer. An
// empty buffer name means the buffer can't receive notifications.
func (s *TypingSender) Input(buffer, text string, now time.Time) []TypingAction {
	var out []TypingAction
	if s.state != "" && s.buffer != buffer {
		out = append(out, TypingAction{s.buffer, "done"})
		s.state = ""
	}
	if buffer == "" || !TypingEligible(text) {
		if s.state != "" {
			out = append(out, TypingAction{s.buffer, "done"})
			s.state = ""
		}
		return out
	}
	s.buffer, s.lastKey = buffer, now
	if s.state != "active" || now.Sub(s.lastSent) >= resendEvery {
		out = append(out, TypingAction{buffer, "active"})
		s.state, s.lastSent = "active", now
	}
	return out
}

// Idle reports "paused" once typing has stopped for a few seconds with text
// still in the composer.
func (s *TypingSender) Idle(now time.Time) []TypingAction {
	if s.state == "active" && now.Sub(s.lastKey) >= pauseAfter {
		s.state = "paused"
		return []TypingAction{{s.buffer, "paused"}}
	}
	return nil
}

// Pending reports whether a notification is in flight, so a caller knows to
// keep its clock running.
func (s *TypingSender) Pending() bool { return s.state != "" }

// Sent resets after a message is sent; the message itself ends the notification.
func (s *TypingSender) Sent() { s.state = "" }

// Stop ends any notification in flight, e.g. when the network disconnects.
func (s *TypingSender) Stop() []TypingAction {
	if s.state == "" {
		return nil
	}
	a := TypingAction{s.buffer, "done"}
	s.state = ""
	return []TypingAction{a}
}
