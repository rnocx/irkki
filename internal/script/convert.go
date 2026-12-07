package script

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"time"

	lua "github.com/yuin/gopher-lua"
)

const maxDepth = 8

// toGo converts a Lua value made of strings, numbers, booleans and tables of
// those into something encoding/json can write.
func toGo(v lua.LValue, depth int) (any, error) {
	if depth > maxDepth {
		return nil, errors.New("table nested too deeply")
	}
	switch x := v.(type) {
	case lua.LString:
		return string(x), nil
	case lua.LNumber:
		f := float64(x)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, errors.New("number is not finite")
		}
		return f, nil
	case lua.LBool:
		return bool(x), nil
	case *lua.LTable:
		n := x.Len()
		count := 0
		x.ForEach(func(_, _ lua.LValue) { count++ })
		if count == n && n > 0 {
			arr := make([]any, 0, n)
			for i := 1; i <= n; i++ {
				e, err := toGo(x.RawGetInt(i), depth+1)
				if err != nil {
					return nil, err
				}
				arr = append(arr, e)
			}
			return arr, nil
		}
		obj := map[string]any{}
		var ferr error
		x.ForEach(func(k, val lua.LValue) {
			if ferr != nil {
				return
			}
			ks, ok := k.(lua.LString)
			if !ok {
				ferr = errors.New("table keys must be strings or a plain list")
				return
			}
			e, err := toGo(val, depth+1)
			if err != nil {
				ferr = err
				return
			}
			obj[string(ks)] = e
		})
		return obj, ferr
	}
	return nil, fmt.Errorf("cannot store a %s", v.Type())
}

// toLua is the reverse of toGo for values decoded from JSON.
func toLua(L *lua.LState, v any) lua.LValue {
	switch x := v.(type) {
	case string:
		return lua.LString(x)
	case float64:
		return lua.LNumber(x)
	case int:
		return lua.LNumber(x)
	case int64:
		return lua.LNumber(x)
	case bool:
		return lua.LBool(x)
	case time.Time:
		return lua.LNumber(x.Unix())
	case []any:
		t := L.CreateTable(len(x), 0)
		for _, e := range x {
			t.Append(toLua(L, e))
		}
		return t
	case []string:
		t := L.CreateTable(len(x), 0)
		for _, e := range x {
			t.Append(lua.LString(e))
		}
		return t
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		t := L.CreateTable(0, len(x))
		for _, k := range keys {
			t.RawSetString(k, toLua(L, x[k]))
		}
		return t
	}
	return lua.LNil
}
