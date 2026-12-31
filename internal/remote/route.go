package remote

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/rnocx/irkki/internal/relay"
)

// IsService reports a services nickname such as NickServ.
func IsService(nick string) bool { return strings.HasSuffix(strings.ToLower(nick), "serv") }

// SecretChat reports a chat the user may type a password into. Q and X are
// QuakeNet's and Undernet's services. This is kept apart from
// core.serviceName, which also decides whose notices count as personal.
func SecretChat(nick string) bool {
	return IsService(nick) || strings.EqualFold(nick, "Q") || strings.EqualFold(nick, "X")
}

// Chat is a shared buffer that may carry a command typed in a server buffer,
// which has no counterpart on the host.
type Chat struct {
	ID       relay.ID
	Server   string
	Writable bool
	Channel  bool
	// Has reports whether a nickname is in the channel.
	Has func(nick string) bool
}

// Route picks the chat that carries a command typed in the server buffer of
// server, or of no particular network when it is "".
func Route(server, text string, chats []Chat) (relay.ID, error) {
	fields := strings.Fields(text)
	if len(fields) == 0 || !strings.HasPrefix(text, "/") {
		return 0, errors.New("select a channel to chat, or type a /command")
	}
	command := strings.ToLower(fields[0])
	switch command {
	case "/join", "/nick", "/away", "/msg", "/notice", "/ctcp", "/query", "/whois":
	case "/part":
		if len(fields) < 2 || !strings.ContainsAny(fields[1][:1], "#&!+") {
			return 0, errors.New("name a channel, as in /part #channel, or select it")
		}
	case "/mode":
		// Modes without a target would change whichever channel carries them.
		if len(fields) < 2 || strings.ContainsAny(fields[1][:1], "+-") {
			return 0, errors.New("name a target, as in /mode #channel +m, or select the channel")
		}
	case "/invite":
		if len(fields) < 3 || !strings.ContainsAny(fields[2][:1], "#&!+") {
			return 0, errors.New("use /invite nick #channel here, or select the channel")
		}
	default:
		return 0, fmt.Errorf("%s needs a channel · select one first", command)
	}
	var servers []string
	var usable []Chat
	for _, c := range chats {
		if !c.Writable {
			continue
		}
		if !slices.Contains(servers, c.Server) {
			servers = append(servers, c.Server)
		}
		if server == "" || c.Server == server {
			usable = append(usable, c)
		}
	}
	if server == "" && len(servers) > 1 {
		return 0, errors.New("the host shares several networks · click one of them first")
	}
	// Channels carry every command. A private chat carries only some.
	slices.SortStableFunc(usable, func(x, y Chat) int {
		rank := func(c Chat) int {
			if c.Channel {
				return 0
			}
			return 1
		}
		return rank(x) - rank(y)
	})
	if len(usable) == 0 {
		return 0, errors.New("the host shares no writable buffer on this network")
	}
	// These reach only someone the host can see in the channel.
	if len(fields) > 1 && (command == "/msg" || command == "/query" || command == "/whois") && !IsService(fields[1]) {
		for _, c := range usable {
			if c.Channel && c.Has != nil && c.Has(fields[1]) {
				return c.ID, nil
			}
		}
		return 0, fmt.Errorf("%s isn't in a channel the host shares", fields[1])
	}
	return usable[0].ID, nil
}
