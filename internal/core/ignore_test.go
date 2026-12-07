package core

import (
	"testing"

	"github.com/rnocx/irkki/internal/irc"
)

func TestIgnoredMatchesNicksAndMasks(t *testing.T) {
	r := irc.NewRoster()
	rules := []string{"Troll", "*!*@bad.example", "a?c!*@*"}
	for prefix, want := range map[string]bool{
		"troll!u@h":           true,
		"bob!u@x.bad.example": false,
		"bob!u@bad.example":   true,
		"abc!z@y":             true,
		"abbc!z@y":            false,
		"friend!u@h":          false,
	} {
		if got := Ignored(r, rules, prefix); got != want {
			t.Errorf("%s = %v, want %v", prefix, got, want)
		}
	}
}

func TestEditIgnoresAddsOnceRemovesAndCaps(t *testing.T) {
	r := irc.NewRoster()
	rules, ok := EditIgnores(r, nil, "Troll", false)
	rules, _ = EditIgnores(r, rules, "troll", false)
	if !ok || len(rules) != 1 {
		t.Fatalf("rules = %v", rules)
	}
	rules, _ = EditIgnores(r, rules, "TROLL", true)
	if len(rules) != 0 {
		t.Fatalf("rules = %v", rules)
	}
	full := make([]string, MaxIgnoreRules)
	for i := range full {
		full[i] = string(rune('a'+i%26)) + string(rune('a'+i/26))
	}
	if _, ok := EditIgnores(r, full, "extra", false); ok {
		t.Fatal("grew past the cap")
	}
}
