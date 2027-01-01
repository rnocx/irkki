package tui

import (
	"strings"

	"github.com/rnocx/irkki/internal/core"
)

// Access commands stay local even when a feature is excluded at build time.
// localCommand is localAccess for the open buffer. In a WeeChat buffer /server
// is WeeChat's own.
func (a *app) localCommand(text string) (string, []string, bool) {
	cmd, args, ok := localAccess(text)
	if ok && cmd == "/server" && a.selected.n != nil && core.IsWeeChatBackend(a.selected.n.profile.Backend) {
		return "", nil, false
	}
	// WeeChat has an /upgrade of its own, reached the same way.
	if ok && cmd == "/upgrade" && a.selected.n != nil && core.IsWeeChatBackend(a.selected.n.profile.Backend) && !strings.HasPrefix(strings.ToLower(text), "/irkki ") {
		return "", nil, false
	}
	return cmd, args, ok
}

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
	case "/web", "/relay", "/remote", "/server", "/upgrade":
		if strings.ContainsAny(text, "\r\n\x00") {
			return cmd, []string{"help"}, true
		}
		return cmd, f[1:], true
	}
	return "", nil, false
}
