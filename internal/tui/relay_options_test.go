//go:build !noweb

package tui

import (
	"strings"
	"testing"
)

func TestRelayAddNamesTheMistake(t *testing.T) {
	for args, want := range map[string]string{
		"api 9000 -readonly":               "did you mean -read-only?",
		"api 9000 -bogus":                  "unknown option · see /relay help",
		"api 9000 -channel":                "needs a value",
		"api 9000 -channel #go":            "needs a value",
		"api 9000 -read-only=yes":          "takes no value",
		"api 9000 -allow-plain 100.64.1.2": "address before the options",
	} {
		_, err := relayConfig(strings.Fields(args))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", args, err)
		}
	}
}
