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
