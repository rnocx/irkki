package script

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	lua "github.com/yuin/gopher-lua"

	"github.com/rnocx/irkki/internal/command"
)

var commandRE = regexp.MustCompile(`^/[a-z][a-z0-9_-]{0,31}$`)

const (
	maxUsage   = 100
	maxSummary = 200
)

// CommandInfo describes a command a script registered.
type CommandInfo struct {
	Name    string
	Usage   string
	Summary string
	Script  string
}

type cmdEntry struct {
	info  CommandInfo
	owner *Script
	fn    *lua.LFunction
}

// claim reserves name for a script. Built-in commands, their aliases and other
// scripts' commands can't be taken.
func (m *Manager) claim(e *cmdEntry) error {
	if _, ok := command.Lookup(e.info.Name); ok {
		return fmt.Errorf("%s is a built-in command", e.info.Name)
	}
	m.cmu.Lock()
	defer m.cmu.Unlock()
	if old, ok := m.cmds[e.info.Name]; ok {
		return fmt.Errorf("%s is already registered by script %s", e.info.Name, old.info.Script)
	}
	if m.cmds == nil {
		m.cmds = map[string]*cmdEntry{}
	}
	m.cmds[e.info.Name] = e
	return nil
}

// release drops every command a script registered.
func (m *Manager) release(s *Script) {
	m.cmu.Lock()
	defer m.cmu.Unlock()
	for name, e := range m.cmds {
		if e.owner == s {
			delete(m.cmds, name)
		}
	}
}

// Commands lists the registered script commands by name, for /help and completion.
func (m *Manager) Commands() []CommandInfo {
	m.cmu.RLock()
	defer m.cmu.RUnlock()
	out := make([]CommandInfo, 0, len(m.cmds))
	for _, e := range m.cmds {
		out = append(out, e.info)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Command looks up a script command by its lowercase name.
func (m *Manager) Command(name string) (CommandInfo, bool) {
	m.cmu.RLock()
	defer m.cmu.RUnlock()
	if e, ok := m.cmds[name]; ok {
		return e.info, true
	}
	return CommandInfo{}, false
}

// CommandContext is where a command was typed.
type CommandContext struct{ Network, Buffer string }

// RunCommand calls a script command with the text after its name. It blocks for
// as long as the handler takes (which is limited), so call it from a worker. The
// script's own errors are reported through Report; the returned error is for
// commands that could not be started.
func (m *Manager) RunCommand(name, args string, c CommandContext) error {
	return m.RunOwnedCommand("", name, args, c)
}

// RunOwnedCommand prevents a queued UI action from invoking another script.
func (m *Manager) RunOwnedCommand(owner, name, args string, c CommandContext) error {
	m.cmu.RLock()
	e, ok := m.cmds[name]
	m.cmu.RUnlock()
	if !ok || owner != "" && owner != e.info.Script {
		return fmt.Errorf("no script command %s", name)
	}
	if e.owner.Disabled() {
		return fmt.Errorf("script %s has stopped after errors; /script reload %s", e.info.Script, e.info.Script)
	}
	_, err := e.owner.callWith(e.fn, func(L *lua.LState) []lua.LValue {
		ctx := L.CreateTable(0, 3)
		ctx.RawSetString("network", lua.LString(c.Network))
		ctx.RawSetString("buffer", lua.LString(c.Buffer))
		argv := L.NewTable()
		for _, f := range strings.Fields(args) {
			argv.Append(lua.LString(f))
		}
		ctx.RawSetString("argv", argv)
		return []lua.LValue{lua.LString(args), ctx}
	})
	m.trace(e.owner, name, err)
	if err != nil && err != errNotRunning {
		return nil // already reported by the script's error path
	}
	return err
}

// apiCommand implements irkki.command(name, {usage, summary}, fn).
func (s *Script) apiCommand(L *lua.LState) int {
	name := L.CheckString(1)
	if !commandRE.MatchString(name) {
		L.ArgError(1, "command names are a slash and 1-32 lowercase letters, digits, - or _")
	}
	opts := L.OptTable(2, L.NewTable())
	fn := L.CheckFunction(3)
	field := func(key string, max int) string {
		v := opts.RawGetString(key)
		if v == lua.LNil {
			return ""
		}
		str, ok := v.(lua.LString)
		if !ok {
			L.ArgError(2, key+" must be a string")
		}
		if len(str) > max || strings.ContainsAny(string(str), "\r\n\x00") {
			L.ArgError(2, key+" must be one line of at most "+fmt.Sprint(max)+" bytes")
		}
		return string(str)
	}
	e := &cmdEntry{
		info:  CommandInfo{Name: name, Usage: field("usage", maxUsage), Summary: field("summary", maxSummary), Script: s.Header.Name},
		owner: s, fn: fn,
	}
	if s.nhandler >= s.limits.Handlers {
		L.RaiseError("too many handlers (max %d)", s.limits.Handlers)
	}
	if s.mgr == nil {
		L.RaiseError("commands are not available here")
	}
	if err := s.mgr.claim(e); err != nil {
		L.RaiseError("%v", err)
	}
	s.nhandler++
	return 0
}
