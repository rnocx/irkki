package irc

import (
	"strings"
	"testing"
)

func FuzzParse(f *testing.F) {
	for _, seed := range []string{"PING :server", ":nick!u@h PRIVMSG #go :hello", "@time=2026-11-10T10:00:00Z;batch=a :s PRIVMSG #go :hi", ":", "@broken", ""} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, line string) {
		if len(line) > 64<<10 {
			t.Skip()
		}
		m, err := Parse(line)
		if err == nil && (m.Command == "" || m.Command != strings.ToUpper(m.Command)) {
			t.Fatal("invalid parsed command", m)
		}
	})
}
