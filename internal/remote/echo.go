package remote

import (
	"slices"
	"strings"

	"github.com/rnocx/irkki/internal/relayapi"
)

// Echo records which /server or /remote command some output answers. Only parts
// known to hold no secret are repeated, so a password typed by mistake is not
// kept on screen.
func Echo(cmd string, args []string) string {
	if len(args) == 0 {
		return "> " + cmd
	}
	verb := strings.ToLower(args[0])
	// Only the verb: what follows names servers and accounts.
	if cmd == "/server" {
		if verb == "list" || verb == "cert" || verb == "unpin" || slices.Contains(relayapi.ServerVerbs, verb) {
			return "> /server " + verb
		}
		return "> /server …"
	}
	if !slices.Contains([]string{"add", "connect", "reconnect", "disconnect", "remove", "status", "list", "autoconnect", "run"}, verb) {
		return "> " + cmd + " …"
	}
	shown, rest := []string{"> " + cmd, verb}, args[1:]
	complete := len(rest) == 0
	switch {
	case verb == "run":
		if len(rest) > 1 && NamePattern.MatchString(rest[0]) {
			// The answer names the network, so what was typed isn't repeated.
			if request, target, ok := HostRequest(rest[1:]); ok {
				shown, complete = append(shown, rest[0], request), target == ""
			}
		}
	case len(rest) > 0 && NamePattern.MatchString(rest[0]):
		shown = append(shown, rest[0])
		tail := rest[1:]
		complete = len(tail) == 0
		if verb == "add" && len(tail) > 0 {
			plain := len(tail) == 2 && tail[1] == "-allow-plain"
			if u, err := relayapi.Endpoint(tail[0], plain); err == nil && (len(tail) == 1 || plain) {
				shown, complete = append(shown, u.String()), true
				if plain {
					shown = append(shown, "-allow-plain")
				}
			}
		}
		if verb == "autoconnect" && len(tail) == 1 && (tail[0] == "on" || tail[0] == "off") {
			shown, complete = append(shown, tail[0]), true
		}
	}
	if !complete {
		shown = append(shown, "…")
	}
	return strings.Join(shown, " ")
}
