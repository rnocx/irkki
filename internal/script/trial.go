package script

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	lua "github.com/yuin/gopher-lua"
)

// trialHost captures the last output and has no access to the user's session.
// Host calls are serialized by the trial script's mutex.
type trialHost struct{ last string }

func (*trialHost) Context() *Context {
	return &Context{Selected: BufferRef{"sample", "#test"}, Networks: []NetContext{{ID: "sample", Name: "sample", Nick: "me", Buffers: []string{"#test"}}}}
}
func (h *trialHost) Print(text string)              { h.last = text }
func (h *trialHost) Notify(text string)             { h.last = text }
func (h *trialHost) Send(_, _, text string, _ bool) { h.last = "Would send " + text }
func (h *trialHost) WindowPrint(_, _, text string)  { h.last = text }
func (*trialHost) WindowOpen(string, string)        {}
func (*trialHost) WindowClear(string, string)       {}
func (*trialHost) WindowShow(string, string)        {}
func (*trialHost) WindowClose(string, string)       {}
func (*trialHost) WindowsClosed(string)             {}

// TryEvent runs a draft with isolated storage, no permissions and a fake
// connection. No code or registrations enter the live manager.
func TryEvent(text, event string) (string, error) {
	if !events[event] || len(text) > maxScriptSize {
		return "", fmt.Errorf("unknown event or oversized draft")
	}
	dir, err := os.MkdirTemp("", "irkki-trial-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "trial.lua")
	if err = os.WriteFile(path, []byte(text), 0600); err != nil {
		return "", err
	}
	m := NewManager(dir, nil)
	host := &trialHost{}
	m.Host = host
	s := newScript(source{entry: path, header: Header{Name: "trial"}}, m)
	if err = s.run(); err != nil {
		return "", err
	}
	defer s.Close()
	handlers := s.Handlers(event)
	if len(handlers) == 0 {
		return "", fmt.Errorf("no handler for %s", event)
	}
	fields := map[string]any{"network": "sample", "buffer": "#test", "nick": "iris", "text": "Hello from #test", "time": time.Now(), "count": 3, "away": true, "attempt": 1, "delay": 5, "split": "#other", "horizontal": true, "self": false, "action": false, "highlight": false, "reason": "leaving"}
	for _, fn := range handlers {
		if _, err = s.callWith(fn, func(L *lua.LState) []lua.LValue { return []lua.LValue{eventTable(L, fields)} }); err != nil {
			return "", err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if host.last != "" {
		return host.last, nil
	}
	if label := s.Status(); label != "" {
		return label, nil
	}
	return "Completed", nil
}
