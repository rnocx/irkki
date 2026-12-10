package script

import (
	"github.com/rnocx/irkki/internal/sysinfo"
	lua "github.com/yuin/gopher-lua"
)

// apiSysinfo collects outside the Lua handler's time budget. Scripts can only
// request this fixed summary, never choose a command or a file to read.
func (s *Script) apiSysinfo(L *lua.LState) int {
	if !s.granted(PermSysinfo) {
		L.RaiseError("irkki.sysinfo needs the %q permission", PermSysinfo)
	}
	fn := L.CheckFunction(1)
	if !s.sysinfoBusy.CompareAndSwap(false, true) {
		L.RaiseError("system information collection is already in progress")
	}
	collect := s.collectSysinfo
	if collect == nil {
		collect = sysinfo.Summary
	}
	go func() {
		defer s.sysinfoBusy.Store(false)
		summary := collect()
		s.callWith(fn, func(L *lua.LState) []lua.LValue {
			return []lua.LValue{lua.LNil, lua.LString(summary)}
		})
	}()
	return 0
}
