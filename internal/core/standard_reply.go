package core

import (
	"strings"

	"github.com/rnocx/irkki/internal/irc"
)

// StandardReply turns an IRCv3 FAIL, WARN or NOTE into a line a person can read.
// The wire form is "FAIL <command> <code> [<context>...] :<description>".
// target is the channel the reply names in its context, or "Server" when it
// doesn't name one. ok is false for any other message or a malformed reply.
func StandardReply(m irc.Message) (target, text string, ok bool) {
	switch m.Command {
	case "FAIL", "WARN", "NOTE":
	default:
		return "", "", false
	}
	if len(m.Params) < 3 {
		return "", "", false
	}
	command, code := m.Params[0], m.Params[1]
	description := m.Params[len(m.Params)-1]
	target = "Server"
	var context []string
	for _, c := range m.Params[2 : len(m.Params)-1] {
		if target == "Server" && c != "" && strings.ContainsAny(c[:1], "#&!+") {
			target = c
			continue
		}
		context = append(context, c)
	}
	var b strings.Builder
	b.WriteString(m.Command)
	if command != "*" {
		b.WriteString(" " + command)
	}
	b.WriteString(" (" + code + ")")
	if len(context) > 0 {
		b.WriteString(" " + strings.Join(context, " "))
	}
	b.WriteString(": " + description)
	return target, b.String(), true
}
