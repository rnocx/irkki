package tui

import "strings"

// Keep /web local even in a noweb build so arguments never reach a relay.
func webArgs(text string) ([]string, bool) {
	if !strings.HasPrefix(text, "/") {
		return nil, false
	}
	f := strings.Fields(text)
	if len(f) > 1 && strings.EqualFold(f[0], "/irkki") {
		f = f[1:]
		f[0] = "/" + strings.TrimPrefix(f[0], "/")
	}
	if len(f) == 0 || !strings.EqualFold(f[0], "/web") {
		return nil, false
	}
	if strings.ContainsAny(text, "\r\n\x00") {
		return []string{"help"}, true
	}
	return f[1:], true
}
