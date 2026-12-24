package script

import (
	"strings"
	"time"

	lua "github.com/yuin/gopher-lua"
)

// MessageEvent is an incoming chat line offered to the message handlers.
type MessageEvent struct {
	Network, Buffer, Nick, Text string
	Action, Self, Highlight     bool
	Time                        time.Time
}

// InputEvent is a line the user typed that is not a slash command.
type InputEvent struct {
	Network, Buffer, Text string
}

// Verdict is the combined answer of a handler chain.
type Verdict struct {
	Hide    bool   // a handler returned false
	Text    string // the text after every rewrite
	Changed bool   // Text differs from what was offered
}

// oneLine makes a rewritten string safe to store as a single line.
func oneLine(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r == 0 {
			return -1
		}
		return r
	}, s)
}

// chain runs the handlers for event in load order. fields gives the event
// table for the current text. A false result stops the chain and hides; a
// string result becomes the text the next handler sees.
func (m *Manager) chain(event, text string, fields func(text string) map[string]any) Verdict {
	v := Verdict{Text: text}
	for _, s := range m.snapshot() {
		for _, h := range s.Handlers(event) {
			cur := v.Text
			ret, err := s.callWith(h, func(L *lua.LState) []lua.LValue {
				return []lua.LValue{eventTable(L, fields(cur))}
			})
			m.trace(s, event, err)
			if err != nil {
				continue
			}
			switch r := ret.(type) {
			case lua.LBool:
				if !bool(r) {
					v.Hide = true
					return v
				}
			case lua.LString:
				if t := oneLine(string(r)); t != v.Text {
					v.Text, v.Changed = t, true
				}
			}
		}
	}
	return v
}

// Wants reports whether any running script handles event. It is cheap and never
// waits on a script, so the UI goroutine can call it on every line.
func (m *Manager) Wants(event string) bool {
	for _, s := range m.snapshot() {
		if len(s.Handlers(event)) > 0 {
			return true
		}
	}
	return false
}

// Message runs the message handlers. It blocks for as long as the handlers take
// (each is limited), so call it from a worker goroutine, not the UI's.
func (m *Manager) Message(ev MessageEvent) Verdict {
	return m.chain("message", ev.Text, func(text string) map[string]any {
		return map[string]any{
			"network": ev.Network, "buffer": ev.Buffer, "nick": ev.Nick, "text": text,
			"action": ev.Action, "self": ev.Self, "highlight": ev.Highlight, "time": ev.Time,
		}
	})
}

// Input runs the input handlers, with the same rules as Message.
func (m *Manager) Input(ev InputEvent) Verdict {
	return m.chain("input", ev.Text, func(text string) map[string]any {
		return map[string]any{"network": ev.Network, "buffer": ev.Buffer, "text": text}
	})
}

func eventTable(L *lua.LState, fields map[string]any) *lua.LTable {
	t := L.CreateTable(0, len(fields))
	for k, v := range fields {
		t.RawSetString(k, toLua(L, v))
	}
	return t
}

type emitJob struct {
	event  string
	fields map[string]any
	only   string // when set, only the script with this name hears it
}

// Emit queues a notification event (join, part, quit, connect, disconnect,
// buffer). It never blocks: if the queue is full the event is dropped.
func (m *Manager) Emit(event string, fields map[string]any) {
	if !m.Wants(event) {
		return
	}
	m.qOnce.Do(func() {
		m.queue = make(chan emitJob, 256)
		go m.emitLoop()
	})
	select {
	case m.queue <- emitJob{event: event, fields: fields}:
	default:
	}
}

// queueReady tells one script it is loaded and the client is up. It never
// blocks and does not take the manager lock, so loadLocked can call it.
func (m *Manager) queueReady(name string) {
	m.qOnce.Do(func() {
		m.queue = make(chan emitJob, 256)
		go m.emitLoop()
	})
	select {
	case m.queue <- emitJob{event: "ready", fields: map[string]any{}, only: name}:
	default:
	}
}

func (m *Manager) emitLoop() {
	for {
		select {
		case <-m.done:
			return
		case job := <-m.queue:
			m.notify(job)
		}
	}
}

func (m *Manager) notify(job emitJob) {
	for _, s := range m.snapshot() {
		if job.only != "" && s.Header.Name != job.only {
			continue
		}
		for _, h := range s.Handlers(job.event) {
			_, err := s.callWith(h, func(L *lua.LState) []lua.LValue { return []lua.LValue{eventTable(L, job.fields)} })
			m.trace(s, job.event, err)
		}
	}
}

func (m *Manager) trace(s *Script, event string, err error) {
	if m.Trace != nil {
		m.Trace(s.Header.Name, event, err)
	}
}

// Status returns the latest short label published by this script.
func (s *Script) Status() string {
	if v := s.status.Load(); v != nil && !s.Disabled() {
		return *v
	}
	return ""
}
