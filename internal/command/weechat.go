package command

import (
	"fmt"
	"strings"
)

// WeeChatRoute is consulted only for WeeChat profiles, before script dispatch
// or local arity checks. A forced local command must never fall through to input.
type WeeChatRoute struct {
	Text          string
	Local, Remote bool
	Options       bool
}

func RouteWeeChat(text string, terminal bool) (WeeChatRoute, error) {
	inv := Parse(text)
	switch inv.Name {
	case "/set", "/fset":
		// Leave assignments, flags and native filter expressions to WeeChat.
		if len(inv.Fields) <= 1 && !strings.HasPrefix(inv.Rest, "-") &&
			!strings.ContainsAny(text, "=\r\n\x00") && inv.Rest != "diff" && inv.Rest != "env" {
			return WeeChatRoute{Options: true, Text: inv.Rest}, nil
		}
		return WeeChatRoute{Remote: true, Text: text}, nil
	case "/ignore":
		// Explicit WeeChat syntax is remote. Bare masks retain Irkki's local behavior.
		fields := strings.Fields(inv.Rest)
		if len(fields) > 0 && !strings.ContainsAny(text, "\r\n\x00") {
			switch strings.ToLower(fields[0]) {
			case "list", "add", "addreplace", "del":
				return WeeChatRoute{Remote: true, Text: "/ignore " + inv.Rest}, nil
			}
		}
		return WeeChatRoute{Text: text}, nil
	case "/wc", "/weechat", "/irkki":
	default:
		return WeeChatRoute{Text: text}, nil
	}
	body := strings.TrimPrefix(inv.Rest, "/")
	if body == "" || strings.HasPrefix(body, "/") || strings.ContainsAny(text, "\r\n\x00") || strings.HasPrefix(body, " ") {
		return WeeChatRoute{}, fmt.Errorf("Usage: %s command [arguments]", inv.Name)
	}
	if inv.Name != "/irkki" {
		return WeeChatRoute{Text: "/" + body, Remote: true}, nil
	}
	local := Parse("/" + body)
	if !LocalWeeChatCommand(local.Name, terminal) {
		return WeeChatRoute{}, fmt.Errorf("%s is not an Irkki command here. Use /wc for WeeChat commands.", local.Name)
	}
	return WeeChatRoute{Text: local.Normalized(), Local: true}, nil
}

// LocalWeeChatCommand excludes operations that inherently send IRC commands.
// /clear is also handled locally on a WeeChat terminal connection.
func LocalWeeChatCommand(name string, terminal bool) bool {
	switch name {
	case "/clear":
		return true
	case "/masks", "/join", "/part", "/query", "/msg", "/me", "/nick", "/whois", "/topic", "/list", "/op", "/deop", "/voice", "/devoice", "/kick", "/ban", "/unban", "/ctcp":
		return false
	}
	spec, ok := Lookup(name)
	return ok && spec.Where&flag(terminal) != 0
}
