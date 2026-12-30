package tui

import "strings"

// Access commands stay local even when a feature is excluded at build time.
func localAccess(text string) (string, []string, bool) {
	if !strings.HasPrefix(text, "/") {
		return "", nil, false
	}
	f := strings.Fields(text)
	if len(f) > 1 && strings.EqualFold(f[0], "/irkki") {
		f = f[1:]
		f[0] = "/" + strings.TrimPrefix(f[0], "/")
	}
	cmd := strings.ToLower(f[0])
	switch cmd {
	case "/web", "/relay", "/remote":
		if strings.ContainsAny(text, "\r\n\x00") {
			return cmd, []string{"help"}, true
		}
		return cmd, f[1:], true
	}
	return "", nil, false
}
