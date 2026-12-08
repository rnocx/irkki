package core

import "strings"

func IsInjectedBackend(kind string) bool {
	return kind == "injected-api"
}

// IsWeeChatBackend reports whether the profile talks to a WeeChat relay.
func IsWeeChatBackend(kind string) bool { return kind == "weechat" }

// WeeChatOwnsCommand is true for slash commands that WeeChat answers itself
// even when a script of ours registered the same name. /otr is WeeChat's own
// plugin there, with its own subcommands, so it must not reach Irkki's OTR.
func WeeChatOwnsCommand(backend, name string) bool {
	return IsWeeChatBackend(backend) && strings.EqualFold(name, "/otr")
}

// WeeChatHelp decides where a /help line goes. WeeChat has its own /help, with
// the documentation of every command and option, so on a WeeChat profile the
// line is sent to WeeChat. Irkki's help stays reachable as "/help irkki",
// optionally followed by the command to describe. forward says whether to send
// text to WeeChat; otherwise local is the line Irkki should handle, which is
// text unchanged unless it was "/help irkki ...".
func WeeChatHelp(backend, text string) (forward bool, local string) {
	fields := strings.Fields(text)
	if !IsWeeChatBackend(backend) || len(fields) == 0 || !strings.EqualFold(fields[0], "/help") {
		return false, text
	}
	if len(fields) > 1 && strings.EqualFold(fields[1], "irkki") {
		return false, strings.TrimSpace("/help " + strings.Join(fields[2:], " "))
	}
	return true, text
}
