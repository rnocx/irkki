package script

import (
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestStringReplacementIsBoundedBeforeExpansion(t *testing.T) {
	m, _ := setup(t, map[string]string{
		"bomb.lua": `string.gsub(string.rep("a", 1000), "a", string.rep("b", 2048))`,
	})
	// This checks the size bound, not speed. The default test deadline is short
	// enough to trip first on a slow runner running under the race detector.
	m.Limits.Load = 10 * time.Second
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	err := m.Load("bomb")
	runtime.ReadMemStats(&after)
	if err == nil || !strings.Contains(err.Error(), "string result too large") {
		t.Fatalf("expansion was not rejected: %v", err)
	}
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 32<<20 {
		t.Fatalf("bounded replacement allocated %d bytes", allocated)
	}
}

func TestStringLibraryPreservesLuaPatternsAndReplacements(t *testing.T) {
	m, _ := setup(t, map[string]string{"strings.lua": `
assert(string.rep("ab", 3) == "ababab")
assert(string.upper("hello") == "HELLO")
assert(string.byte("abc", 1, 3) == 97)
assert(string.char(97, 98) == "ab")
assert(string.format("%s %04d %.2f", "hello", 12, 1.5) == "hello 0012 1.50")
local s, n = ("hello  world"):gsub("%s+", " ")
assert(s == "hello world" and n == 1)
assert(("ab"):gsub("(.)", "%1%0%%") == "aa%bb%")
assert(("a b"):gsub("%a", {a="A"}) == "A b")
assert(("a1 b2"):gsub("(%a)(%d)", function(a,b) return b..a end) == "1a 2b")
assert(("unchanged"):gsub(".", function() return false end) == "unchanged")
local kept, count = ("abc"):gsub(".", "X", 0)
assert(kept == "abc" and count == 0)
assert(("abc"):gsub(".", "X", 2) == "XXc")
local a,b,c = ("abc123"):find("(%d+)")
assert(a == 4 and b == 6 and c == "123")
assert(("abc"):match("()b") == 2)
assert(("(a(b)c)"):match("%b()") == "(a(b)c)")
assert(("foo foo"):match("(%a+)%s+%1") == "foo")
local words = {}
for word in ("one two"):gmatch("%a+") do words[#words+1] = word end
assert(table.concat(words, ",") == "one,two")
assert(("abc"):find("b", -2, true) == 2)
`})
	if err := m.Load("strings"); err != nil {
		t.Fatal(err)
	}
}

func TestNativeStringWorkAndFormatLimits(t *testing.T) {
	for name, code := range map[string]string{
		"backtracking":    `string.match(string.rep("a", 100), string.rep("a*", 20).."b")`,
		"large field":     `string.format("%1000000000s", "x")`,
		"dynamic width":   `string.format("%*s", 1000000000, "x")`,
		"many matches":    `string.gsub(string.rep("a", 12000), "a", string.rep("b", 32))`,
		"table expansion": `local s=string.rep("a", 100000); table.concat({s,s,s,s,s,s,s,s,s,s,s,s})`,
	} {
		t.Run(name, func(t *testing.T) {
			m, _ := setup(t, map[string]string{"probe.lua": code})
			if err := m.Load("probe"); err == nil {
				t.Fatal("unbounded native operation accepted")
			}
		})
	}
}
