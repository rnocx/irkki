package core

import (
	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
)

func relayColor(raw string) string {
	if raw == "" {
		return ""
	}
	spans := appearance.Parse(raw + "x")
	if len(spans) == 0 {
		return ""
	}
	return spans[len(spans)-1].Style.FG
}
func SetRelayMembers(r *irc.Roster, target string, root relay.Group, native bool) {
	var members []irc.Member
	var walk func(relay.Group)
	walk = func(g relay.Group) {
		for _, n := range g.Nicks {
			if n.Visible {
				m := irc.Member{Nick: appearance.Plain(n.Name), Prefix: appearance.Plain(n.Prefix)}
				if native {
					m.NickColor = relayColor(n.Color)
					m.PrefixColor = relayColor(n.PrefixColor)
				}
				members = append(members, m)
			}
		}
		for _, child := range g.Groups {
			walk(child)
		}
	}
	walk(root)
	if native {
		r.ReplaceOrderedMembers(target, members)
	} else {
		r.ReplaceMembers(target, members)
	}
}
