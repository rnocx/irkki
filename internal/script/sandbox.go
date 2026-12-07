package script

import (
	"context"
	"runtime/metrics"
	"time"

	lua "github.com/yuin/gopher-lua"
)

// Limits bound what one script may consume.
type Limits struct {
	Call      time.Duration // wall time for one handler call
	Load      time.Duration // wall time for the top level of a script
	Handlers  int           // registered event handlers
	Timers    int           // live timers and intervals
	HeapGrowT uint64        // bytes the process heap may grow during one call
}

// DefaultLimits are the values from the design document.
func DefaultLimits() Limits {
	return Limits{
		Call:      250 * time.Millisecond,
		Load:      time.Second,
		Handlers:  64,
		Timers:    16,
		HeapGrowT: 64 << 20,
	}
}

const (
	maxFailures  = 3
	maxStringRep = 1 << 20
	registryMax  = 1 << 16
	callStackMax = 200
)

// newState builds a Lua state with only the safe standard libraries. os, io,
// debug and package are never opened, and anything that can load code from disk
// or from a string is removed from the base library.
func newState() *lua.LState {
	L := lua.NewState(lua.Options{
		SkipOpenLibs:        true,
		RegistrySize:        1024,
		RegistryMaxSize:     registryMax,
		CallStackSize:       64,
		MinimizeStackMemory: true,
	})
	for _, lib := range []struct {
		name string
		fn   lua.LGFunction
	}{
		{lua.BaseLibName, lua.OpenBase},
		{lua.TabLibName, lua.OpenTable},
		{lua.StringLibName, lua.OpenString},
		{lua.MathLibName, lua.OpenMath},
	} {
		L.Push(L.NewFunction(lib.fn))
		L.Push(lua.LString(lib.name))
		L.Call(1, 0)
	}
	for _, name := range []string{
		"dofile", "loadfile", "load", "loadstring", "require", "module",
		"collectgarbage", "getfenv", "setfenv", "newproxy", "print", "gcinfo",
	} {
		L.SetGlobal(name, lua.LNil)
	}
	if str, ok := L.GetGlobal("string").(*lua.LTable); ok {
		str.RawSetString("dump", lua.LNil)
		boundStrings(L, str)
	}
	if tab, ok := L.GetGlobal("table").(*lua.LTable); ok {
		tab.RawSetString("concat", L.NewFunction(boundedConcat))
	}
	return L
}

// guard runs fn on L with a deadline and a heap growth watch. When either trips,
// the Lua call is cancelled and fn returns the cancellation error.
func guard(L *lua.LState, limit time.Duration, heap uint64, fn func() error) error {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	L.SetContext(ctx)
	defer L.RemoveContext()
	if heap > 0 {
		done := make(chan struct{})
		defer close(done)
		start := heapBytes()
		go func() {
			t := time.NewTicker(5 * time.Millisecond)
			defer t.Stop()
			for {
				select {
				case <-done:
					return
				case <-ctx.Done():
					return
				case <-t.C:
					if h := heapBytes(); h > start && h-start > heap {
						cancel()
						return
					}
				}
			}
		}()
	}
	return fn()
}

func heapBytes() uint64 {
	s := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	metrics.Read(s)
	if s[0].Value.Kind() == metrics.KindUint64 {
		return s[0].Value.Uint64()
	}
	return 0
}
