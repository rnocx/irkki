package core

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/irc"
)

// Relay guests may read the server lines marked Entry.Upstream. Anything not
// marked stays with the host, so these rules only ever add lines to share.

// serviceName matches NickServ, ChanServ and the like. A dot means a server
// name, which is never a service.
func serviceName(nick string) bool {
	return !strings.Contains(nick, ".") && strings.HasSuffix(strings.ToLower(nick), "serv")
}

// upstreamReply reports whether a numeric or server command from a direct
// connection may be shared. 324 and 696 can carry a channel key.
func upstreamReply(m irc.Message) bool {
	switch m.Command {
	case "696":
		return false
	case "324":
		return len(m.Params) < 3 || !strings.Contains(m.Params[2], "k")
	case "ERROR", "INVITE", "WALLOPS", "KILL":
		return true
	}
	return len(m.Command) == 3 && strings.Trim(m.Command, "0123456789") == ""
}

var keyMode = regexp.MustCompile(`(?:^|[\s\[])\+[a-zA-Z]*k`)

// RelayUpstream classifies a server buffer line from a WeeChat or Injected
// relay by its tags. Only tags that name IRC traffic count: untagged lines,
// script output and the host's own input stay with the host. personal marks a
// message, notice or CTCP from someone other than the server or a service.
func RelayUpstream(tags []string, prefix, message string) (upstream, personal bool) {
	nick, server, chat, notice, ctcp := "", false, false, false, false
	for _, tag := range tags {
		if who, ok := strings.CutPrefix(tag, "nick_"); ok {
			nick = who
		}
		switch {
		// /notify lines would show guests whom the host is watching.
		case tag == "self_msg", tag == "irc_696", strings.HasPrefix(tag, "irc_notify"):
			return false, false
		case tag == "irc_324" && keyMode.MatchString(appearance.Plain(message)):
			return false, false
		case tag == "irc_privmsg":
			chat = true
		case tag == "irc_notice":
			chat, notice = true, true
		case tag == "irc_ctcp":
			ctcp = true
		case tag == "irc_error", tag == "irc_invite", tag == "irc_wallops", tag == "irc_snotice", tag == "irc_kill",
			tag == "irc_fail", tag == "irc_warn", tag == "irc_note", numericTag(tag):
			server = true
		}
	}
	// A dot means the server's own name sent it.
	fromServer := strings.Contains(nick, ".")
	switch {
	// Injected doesn't name a CTCP's sender.
	case ctcp:
		return true, !serviceName(nick)
	// WeeChat leaves self_msg off a notice the server echoes back to us, and we
	// may have sent it under an earlier nick. So a person's notice has to look
	// incoming.
	case notice && nick != "" && !fromServer && !serviceName(nick) && !incomingNotice(nick, prefix, message):
		return false, false
	case chat && nick != "":
		return true, !fromServer && !serviceName(nick)
	}
	// Injected tags a live notice from the server or a service by name only.
	return server || fromServer || serviceName(nick), false
}

// incomingNotice reports whether WeeChat formatted a notice as coming from
// nick. Releases print their network prefix, "--" unless configured otherwise,
// and then "nick: text". Newer builds put the nick in the prefix, where our own
// notices also name the target, so a prefix holding the nick decides alone.
func incomingNotice(nick, prefix, message string) bool {
	message = strings.TrimSpace(appearance.Plain(message))
	// WeeChat's wording for a notice you sent, whatever the prefix says.
	if strings.HasPrefix(message, "Notice -> ") {
		return false
	}
	if _, after, ok := strings.Cut(appearance.Plain(prefix), nick); ok {
		return !strings.ContainsFunc(after, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) })
	}
	rest, ok := strings.CutPrefix(message, nick)
	return ok && rest != "" && strings.ContainsRune(":( ", rune(rest[0]))
}

// numericTag matches irc_001 and the like. Message tags arrive as irc_tag_…,
// which must not match.
func numericTag(tag string) bool {
	n, ok := strings.CutPrefix(tag, "irc_")
	return ok && len(n) == 3 && strings.Trim(n, "0123456789") == ""
}
