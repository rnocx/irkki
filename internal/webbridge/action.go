package webbridge

import (
	"context"
	"regexp"
	"strings"
)

// Action describes a single operation. Name is a channel for join and a
// roster nickname for query. Read uses a cursor for the last visible line.
type Action struct {
	Kind                    string
	Network, Buffer, Target uint64
	Name                    string
}

type WhoisProvider interface {
	Whois(context.Context, Action) ([]string, error)
}

type Controller interface {
	Act(context.Context, Action) error
}

// Conservative syntax also keeps relay arguments free of command separators,
// substitutions, options, keys and multi-channel lists.
var channelName = regexp.MustCompile(`^[#&][a-zA-Z0-9._+~-]{1,63}$`)
var queryName = regexp.MustCompile(`^[a-zA-Z_\[\]{}^~][a-zA-Z0-9_\[\]{}^~-]{0,63}$`)

func ValidChannel(name string) bool { return channelName.MatchString(name) }

func (m Action) Valid() bool {
	if m.Network == 0 || m.Target == 0 {
		return false
	}
	switch m.Kind {
	case "join":
		return channelName.MatchString(m.Name)
	case "part", "read":
		return m.Buffer != 0 && m.Name == ""
	case "query", "nick", "whois", "op", "deop", "voice", "devoice", "kick":
		return m.Buffer != 0 && queryName.MatchString(m.Name)
	}
	return false
}

// ValidRelayTopic is separate from Valid so the browser cannot acquire
// topic editing. A lone dash clears the topic. Avoid backend options,
// explicit channel arguments and command expansion in WeeChat.
func (m Action) ValidRelayTopic() bool {
	if m.Kind != "topic" || m.Buffer == 0 || len(m.Name) > 350 {
		return false
	}
	text := strings.TrimSpace(m.Name)
	return text == m.Name && (Send{Network: m.Network, Buffer: m.Buffer, Target: m.Target, Text: text}).Valid() &&
		(text == "-" || !strings.ContainsAny(text[:1], "-#&!+")) && !strings.ContainsAny(text, ";$\\")
}
