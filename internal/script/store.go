package script

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	lua "github.com/yuin/gopher-lua"
)

const maxStoreBytes = 1 << 20

// loadStore reads the script's JSON store the first time it is needed.
func (s *Script) loadStore() {
	if s.store != nil {
		return
	}
	s.store = map[string]any{}
	if s.dataDir == "" {
		return
	}
	b, err := os.ReadFile(filepath.Join(s.dataDir, "store.json"))
	if err != nil {
		return
	}
	var m map[string]any
	if json.Unmarshal(b, &m) == nil && m != nil {
		s.store = m
	}
}

// flushStore writes the store if a handler changed it. Called with s.mu held,
// after a handler returns.
func (s *Script) flushStore() {
	if !s.storeDirty || s.dataDir == "" {
		return
	}
	s.storeDirty = false
	b, err := json.Marshal(s.store)
	if err != nil {
		s.say("store: %v", err)
		return
	}
	if len(b) > maxStoreBytes {
		s.say("store: more than %d bytes, not saved", maxStoreBytes)
		return
	}
	if err := os.MkdirAll(s.dataDir, 0o700); err != nil {
		s.say("store: %v", err)
		return
	}
	tmp := filepath.Join(s.dataDir, "store.json.tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		s.say("store: %v", err)
		return
	}
	if err := os.Rename(tmp, filepath.Join(s.dataDir, "store.json")); err != nil {
		s.say("store: %v", err)
	}
}

func (s *Script) storeTable(L *lua.LState) *lua.LTable {
	t := L.NewTable()
	t.RawSetString("get", L.NewFunction(func(L *lua.LState) int {
		s.loadStore()
		v, ok := s.store[L.CheckString(1)]
		if !ok {
			L.Push(lua.LNil)
		} else {
			L.Push(toLua(L, v))
		}
		return 1
	}))
	t.RawSetString("set", L.NewFunction(func(L *lua.LState) int {
		s.loadStore()
		key := L.CheckString(1)
		v, err := toGo(L.CheckAny(2), 0)
		if err != nil {
			L.ArgError(2, err.Error())
		}
		if v == nil {
			L.ArgError(2, "cannot store nil, use delete")
		}
		s.store[key] = v
		s.storeDirty = true
		return 0
	}))
	t.RawSetString("delete", L.NewFunction(func(L *lua.LState) int {
		s.loadStore()
		key := L.CheckString(1)
		if _, ok := s.store[key]; ok {
			delete(s.store, key)
			s.storeDirty = true
		}
		return 0
	}))
	return t
}

var errNoHost = errors.New("scripting host not available")
