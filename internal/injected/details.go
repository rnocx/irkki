package injected

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/rnocx/irkki/internal/irc"
)

// Whois is scoped to the status buffer of the network that sent it.
type Whois struct {
	Nick string
	Info irc.UserInfo
}

type CommandError struct{ Target, Message string }

func parseWhois(v map[string]json.RawMessage) Whois {
	w := Whois{Nick: str(v, "nick")}
	i := &w.Info
	i.User, i.Host, i.RealName, i.Server = str(v, "ident"), str(v, "hostname"), str(v, "realname"), str(v, "server")
	i.Online, i.OnlineKnown = true, true
	if raw, ok := v["account"]; ok {
		i.AccountKnown = true
		i.Account = scalar(raw)
		if i.Account == "*" {
			i.Account = ""
		}
	}
	if raw, ok := v["away"]; ok {
		i.AwayKnown = true
		i.AwayMessage = scalar(raw)
		i.Away = i.AwayMessage != "" || string(raw) == "true"
	}
	if idle, err := strconv.ParseInt(scalar(v["idle"]), 10, 64); err == nil && idle >= 0 {
		i.IdleSeconds = idle
		i.IdleKnown = true
	}
	i.Channels = strings.Join(stringList(v["channels"]), " ")
	if i.Channels == "" {
		i.Channels = scalar(v["channels"])
	}
	return w
}
