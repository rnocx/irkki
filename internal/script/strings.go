package script

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/rnocx/irkki/internal/script/luapattern"
	lua "github.com/yuin/gopher-lua"
)

// Native library calls do not observe the Lua VM's cancellation checks. Bound
// their inputs before entering Go code and use a cancellable pattern matcher.
func boundStrings(L *lua.LState, lib *lua.LTable) {
	for _, name := range []string{"byte", "char", "len", "lower", "rep", "reverse", "sub", "upper"} {
		fn := lib.RawGetString(name).(*lua.LFunction)
		lib.RawSetString(name, L.NewFunction(func(L *lua.LState) int {
			top := L.GetTop()
			if top > 256 {
				L.RaiseError("too many string arguments")
			}
			for i := 1; i <= top; i++ {
				if value, ok := L.Get(i).(lua.LString); ok && len(value) > maxStringRep {
					L.RaiseError("string input too large")
				}
			}
			if name == "rep" {
				s, count := L.CheckString(1), L.CheckInt(2)
				if count > 0 && len(s) > 0 && count > maxStringRep/len(s) {
					L.RaiseError("string.rep result too large")
				}
			}
			L.Push(fn)
			for i := 1; i <= top; i++ {
				L.Push(L.Get(i))
			}
			L.Call(top, lua.MultRet)
			return L.GetTop() - top
		}))
	}
	lib.RawSetString("find", L.NewFunction(patternFind))
	lib.RawSetString("match", L.NewFunction(patternMatch))
	lib.RawSetString("gsub", L.NewFunction(patternSub))
	lib.RawSetString("gmatch", L.NewFunction(patternEach))
	lib.RawSetString("gfind", lib.RawGetString("gmatch"))
	lib.RawSetString("format", L.NewFunction(boundedFormat))
}

func patternStart(s string, n int) int {
	if n < 0 {
		n = len(s) + n + 1
	}
	return max(0, min(len(s), n-1))
}

func findPattern(L *lua.LState, s, pattern string, start, limit int) []*luapattern.MatchData {
	if len(s) > maxStringRep || len(pattern) > 256 {
		L.RaiseError("pattern input too large")
	}
	matches, err := luapattern.Find(L.Context(), pattern, []byte(s), start, limit)
	if err != nil {
		L.RaiseError("%s", err)
	}
	return matches
}

func capture(L *lua.LState, s string, m *luapattern.MatchData, index int) lua.LValue {
	if index == 1 && m.CaptureLength() == 2 {
		index = 0
	}
	index *= 2
	if index >= m.CaptureLength() {
		L.RaiseError("invalid capture index")
	}
	if m.IsPosCapture(index) {
		return lua.LNumber(m.Capture(index))
	}
	return lua.LString(s[m.Capture(index):m.Capture(index+1)])
}

func pushCaptures(L *lua.LState, s string, m *luapattern.MatchData) int {
	if m.CaptureLength() == 2 {
		L.Push(capture(L, s, m, 0))
		return 1
	}
	n := m.CaptureLength()/2 - 1
	for i := 1; i <= n; i++ {
		L.Push(capture(L, s, m, i))
	}
	return n
}

func patternFind(L *lua.LState) int {
	s, pattern := L.CheckString(1), L.CheckString(2)
	start := patternStart(s, L.OptInt(3, 1))
	if len(s) > maxStringRep || len(pattern) > maxStringRep {
		L.RaiseError("string input too large")
	}
	if L.OptBool(4, false) {
		pos := strings.Index(s[start:], pattern)
		if pos < 0 {
			L.Push(lua.LNil)
			return 1
		}
		L.Push(lua.LNumber(start + pos + 1))
		L.Push(lua.LNumber(start + pos + len(pattern)))
		return 2
	}
	matches := findPattern(L, s, pattern, start, 1)
	if len(matches) == 0 {
		L.Push(lua.LNil)
		return 1
	}
	m := matches[0]
	L.Push(lua.LNumber(m.Capture(0) + 1))
	L.Push(lua.LNumber(m.Capture(1)))
	for i := 1; i < m.CaptureLength()/2; i++ {
		L.Push(capture(L, s, m, i))
	}
	return m.CaptureLength()/2 + 1
}

func patternMatch(L *lua.LState) int {
	s, pattern := L.CheckString(1), L.CheckString(2)
	matches := findPattern(L, s, pattern, patternStart(s, L.OptInt(3, 1)), 1)
	if len(matches) == 0 {
		L.Push(lua.LNil)
		return 1
	}
	return pushCaptures(L, s, matches[0])
}

func patternEach(L *lua.LState) int {
	s, pattern := L.CheckString(1), L.CheckString(2)
	matches := findPattern(L, s, pattern, 0, -1)
	next := 0
	L.Push(L.NewFunction(func(L *lua.LState) int {
		if next >= len(matches) {
			return 0
		}
		m := matches[next]
		next++
		return pushCaptures(L, s, m)
	}))
	return 1
}

func appendString(L *lua.LState, out *strings.Builder, text string) {
	if len(text) > maxStringRep-out.Len() {
		L.RaiseError("string result too large")
	}
	out.WriteString(text)
}

func patternSub(L *lua.LState) int {
	s, pattern := L.CheckString(1), L.CheckString(2)
	L.CheckTypes(3, lua.LTString, lua.LTTable, lua.LTFunction)
	replacement := L.Get(3)
	if text, ok := replacement.(lua.LString); ok && len(text) > maxStringRep {
		L.RaiseError("replacement input too large")
	}
	matches := findPattern(L, s, pattern, 0, L.OptInt(4, -1))
	var out strings.Builder
	end := 0
	for _, m := range matches {
		if ctx := L.Context(); ctx != nil && ctx.Err() != nil {
			L.RaiseError("%s", ctx.Err())
		}
		appendString(L, &out, s[end:m.Capture(0)])
		switch r := replacement.(type) {
		case lua.LString:
			text := string(r)
			for i := 0; i < len(text); i++ {
				if text[i] == '%' && i+1 < len(text) {
					i++
					if text[i] >= '0' && text[i] <= '9' {
						appendString(L, &out, capture(L, s, m, int(text[i]-'0')).String())
					} else if text[i] == '%' {
						appendString(L, &out, "%")
					} else {
						appendString(L, &out, "%"+text[i:i+1])
					}
				} else {
					appendString(L, &out, text[i:i+1])
				}
			}
		default:
			var value lua.LValue
			if table, ok := r.(*lua.LTable); ok {
				value = L.GetTable(table, capture(L, s, m, 1))
			} else {
				L.Push(r)
				n := pushCaptures(L, s, m)
				L.Call(n, 1)
				value = L.Get(-1)
				L.Pop(1)
			}
			if value == lua.LNil || value == lua.LFalse {
				appendString(L, &out, s[m.Capture(0):m.Capture(1)])
			} else if value.Type() == lua.LTString || value.Type() == lua.LTNumber {
				appendString(L, &out, value.String())
			} else {
				L.RaiseError("invalid replacement value")
			}
		}
		end = m.Capture(1)
	}
	appendString(L, &out, s[end:])
	L.Push(lua.LString(out.String()))
	L.Push(lua.LNumber(len(matches)))
	return 2
}

func boundedFormat(L *lua.LState) int {
	format := L.CheckString(1)
	if len(format) > maxStringRep || L.GetTop() > 256 {
		L.RaiseError("string format too large")
	}
	// fmt limits each field's width, but many wide fields can still allocate
	// gigabytes. Check the total before formatting.
	budget := len(format)
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			continue
		}
		i++
		if i < len(format) && format[i] == '%' {
			continue
		}
		field := 64
		for ; i < len(format); i++ {
			ch := format[i]
			if ch == '*' || ch == '[' || ch == ']' {
				L.RaiseError("dynamic format widths and argument indexes are not supported")
			}
			if ch >= '0' && ch <= '9' {
				start := i
				for i < len(format) && format[i] >= '0' && format[i] <= '9' {
					i++
				}
				n, err := strconv.Atoi(format[start:i])
				if err != nil || n > maxStringRep {
					L.RaiseError("string format field too large")
				}
				field += n
				i--
			} else if !strings.ContainsRune(".+-# ", rune(ch)) {
				break
			}
		}
		budget += field
		if budget > maxStringRep {
			L.RaiseError("string format result too large")
		}
	}
	args := make([]any, 0, L.GetTop()-1)
	for i := 2; i <= L.GetTop(); i++ {
		v := L.Get(i)
		if text, ok := v.(lua.LString); ok {
			if len(text) > (maxStringRep-budget)/4 {
				L.RaiseError("string format result too large")
			}
			budget += 4 * len(text) // quoted strings may escape each input byte
		}
		args = append(args, v)
	}
	n := strings.Count(format, "%") - strings.Count(format, "%%")
	out := fmt.Sprintf(format, args[:min(n, len(args))]...)
	if len(out) > maxStringRep {
		L.RaiseError("string format result too large")
	}
	L.Push(lua.LString(out))
	return 1
}

func boundedConcat(L *lua.LState) int {
	table := L.CheckTable(1)
	separator := L.OptString(2, "")
	first, last := L.OptInt(3, 1), L.OptInt(4, table.Len())
	var out strings.Builder
	for i := first; i <= last; i++ {
		if ctx := L.Context(); ctx != nil && ctx.Err() != nil {
			L.RaiseError("%s", ctx.Err())
		}
		if i-first >= registryMax {
			L.RaiseError("too many concatenated values")
		}
		value := table.RawGetInt(i)
		if value.Type() != lua.LTString && value.Type() != lua.LTNumber {
			L.RaiseError("invalid value at index %d for concat", i)
		}
		if i != first {
			appendString(L, &out, separator)
		}
		appendString(L, &out, value.String())
		if i == last {
			break // avoid overflow when last is the largest representable int
		}
	}
	L.Push(lua.LString(out.String()))
	return 1
}
