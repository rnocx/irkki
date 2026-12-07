package script

import (
	"strings"

	lua "github.com/yuin/gopher-lua"
)

const maxIgnoreRule = 128

// controller returns the frontend's steering hooks, or raises when the script
// lacks the "control" permission or the frontend has none.
func (s *Script) controller(L *lua.LState, fn string) Controller {
	if !s.granted(PermControl) {
		L.RaiseError("irkki.%s needs the %q permission", fn, PermControl)
	}
	c, ok := s.host.(Controller)
	if !ok {
		L.RaiseError("irkki.%s is not available in this client", fn)
	}
	return c
}

// apiSwitch implements irkki.switch(buffer): show a buffer that exists.
func (s *Script) apiSwitch(L *lua.LState) int {
	c := s.controller(L, "switch")
	network, name := s.bufferArg(L, 1)
	if !s.hasBuffer(network, name) {
		L.RaiseError("no such buffer: %s %s", network, name)
	}
	if !s.allowSend() {
		L.RaiseError("calling too fast (limit %d, then one per second)", sendBurst)
	}
	c.Switch(network, name)
	return 0
}

func (s *Script) hasBuffer(network, name string) bool {
	ctx := s.ctx()
	if ctx == nil {
		return false
	}
	for _, n := range ctx.Networks {
		if !strings.EqualFold(n.Name, network) {
			continue
		}
		for _, b := range n.Buffers {
			if strings.EqualFold(b, name) {
				return true
			}
		}
	}
	return false
}

// apiIgnore implements irkki.ignore(mask) and irkki.unignore(mask).
func (s *Script) apiIgnore(L *lua.LState, remove bool) int {
	fn := "ignore"
	if remove {
		fn = "unignore"
	}
	c := s.controller(L, fn)
	mask := strings.TrimSpace(L.CheckString(1))
	if mask == "" || len(mask) > maxIgnoreRule || strings.ContainsAny(mask, " ,\r\n\x00") {
		L.ArgError(1, "use a nick or a nick!user@host mask without spaces")
	}
	if !s.allowSend() {
		L.RaiseError("calling too fast (limit %d, then one per second)", sendBurst)
	}
	c.Ignore(mask, remove)
	return 0
}

// apiIgnores implements irkki.ignores(): the rules in force.
func (s *Script) apiIgnores(L *lua.LState) int {
	t := L.NewTable()
	if c := s.ctx(); c != nil {
		for _, r := range c.Ignores {
			t.Append(lua.LString(r))
		}
	}
	L.Push(t)
	return 1
}

// flagNames are the per-buffer settings, as scripts spell them.
var flagNames = map[string]bool{"mute": true, "hide_events": true}

// apiSetting implements irkki.setting(buffer, key) to read a per-buffer
// setting, and irkki.setting(buffer, key, on) to change it (needs control).
func (s *Script) apiSetting(L *lua.LState) int {
	network, name := s.bufferArg(L, 1)
	key := L.CheckString(2)
	if !flagNames[key] {
		L.ArgError(2, `unknown setting (use "mute" or "hide_events")`)
	}
	if L.GetTop() < 3 {
		L.Push(lua.LBool(s.flagOn(network, name, key)))
		return 1
	}
	c := s.controller(L, "setting")
	v, ok := L.Get(3).(lua.LBool)
	if !ok {
		L.ArgError(3, "value must be true or false")
	}
	if !s.hasBuffer(network, name) {
		L.RaiseError("no such buffer: %s %s", network, name)
	}
	if name == "Server" {
		L.RaiseError("the Server buffer has no per-buffer settings")
	}
	if !s.allowSend() {
		L.RaiseError("calling too fast (limit %d, then one per second)", sendBurst)
	}
	c.SetFlag(network, name, key, bool(v))
	return 0
}

func (s *Script) flagOn(network, name, key string) bool {
	ctx := s.ctx()
	if ctx == nil {
		return false
	}
	for _, n := range ctx.Networks {
		if !strings.EqualFold(n.Name, network) {
			continue
		}
		for buffer, flags := range n.Flags {
			if strings.EqualFold(buffer, name) {
				return flags[key]
			}
		}
	}
	return false
}
