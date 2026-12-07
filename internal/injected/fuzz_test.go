package injected

import "testing"

func FuzzDecode(f *testing.F) {
	for _, seed := range []string{`0{"pingInterval":25000,"pingTimeout":20000}`, "2probe", `421["irc:event:message",{}]`, `431[{"ok":true}]`, "42/other,[]", "43[]", "", `42[null]`} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		if len(text) > 64<<10 {
			t.Skip()
		}
		decode(text)
	})
}
