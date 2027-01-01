package remote

import (
	"strings"

	"github.com/rnocx/irkki/internal/webbridge"
)

// The /server command and the answers to it, shared by the apps.

// Adding, editing and removing saved servers, for /server here and for a relay
// guest. Every refusal is a fixed code that is safe to send.
const (
	ServerNameTaken   = "name-taken"
	ServerBadName     = "bad-name"
	ServerBadAddress  = "bad-address"
	ServerBadNick     = "bad-nick"
	ServerBadJoin     = "bad-join"
	ServerBadAccount  = "bad-account"
	ServerNoNick      = "no-nick"
	ServerUnsupported = "unsupported"
	ServerTunnelled   = "tunnelled"
	ServerSaveFailed  = "save-failed"
	ServerSecretLeft  = "secret-left"
	ServerBadType     = "bad-type"
	ServerNeedsSecret = "password-needed"
	ServerNeedsTLS    = "needs-tls"
	ServerNoAccount   = "no-account"
	ServerNoChannels  = "no-channels"
	ServerNoNickname  = "no-nickname"
)

const ServerUsage = "/server list | add NAME ADDRESS [-type=soju|znc|weechat|injected] [-nick=NICK] [-join=#a,#b] [-account=NAME] [-notls] | edit NAME [-name=NEW] [-address=ADDRESS] [-nick=NICK] [-join=#a,#b] [-account=NAME] [-password] | remove NAME | cert NAME | unpin NAME"

type ServerRequest struct {
	Verb, Target string // Target is the server to edit or remove
	Change       webbridge.ServerChange
	Plain        bool
	Password     bool // ask for a new one
}

// ParseServer reads the words after /server. No error repeats what was typed,
// since a password may be in it by mistake.
func ParseServer(words []string) (ServerRequest, string) {
	var r ServerRequest
	if len(words) == 0 {
		r.Verb = "list"
		return r, ""
	}
	r.Verb = strings.ToLower(words[0])
	var names []string
	flagged := false
	for _, word := range words[1:] {
		if !strings.HasPrefix(word, "-") {
			names = append(names, word)
			continue
		}
		key, value, has := strings.Cut(word, "=")
		key = strings.ToLower(key)
		switch {
		case key == "-notls" && !has:
			r.Plain = true
			continue
		case key == "-password" && !has && r.Verb == "edit":
			r.Password, flagged = true, true
			continue
		case !has:
			return r, ServerUsage
		case key == "-name" && r.Verb == "edit":
			r.Change.Name = &value
		case key == "-address" && r.Verb == "edit":
			r.Change.Address = &value
		case key == "-type" && r.Verb == "add":
			switch kind := strings.ToLower(value); kind {
			case "irc":
			case "soju", "znc", "weechat", "injected":
				r.Change.Type = kind
			default:
				return r, "Types are irc, soju, znc, weechat and injected"
			}
		case key == "-nick":
			r.Change.Nick = &value
		case key == "-account":
			r.Change.Account = &value
		case key == "-join":
			join := []string{}
			for _, channel := range strings.Split(value, ",") {
				if channel != "" {
					join = append(join, channel)
				}
			}
			r.Change.Join = &join
		default:
			return r, "Unknown option · passwords are asked for, never typed here · " + ServerUsage
		}
		flagged = true
	}
	switch {
	case r.Verb == "list" && len(names) == 0 && !flagged && !r.Plain:
	case r.Verb == "add" && len(names) == 2:
		r.Change.Name, r.Change.Address = &names[0], &names[1]
	case r.Verb == "add" && len(names) == 1 && r.Change.Type == "injected":
		r.Change.Name = &names[0]
	case r.Verb == "edit" && len(names) > 0 && flagged && !r.Plain:
		r.Target = strings.Join(names, " ")
	case (r.Verb == "remove" || r.Verb == "cert" || r.Verb == "unpin") && len(names) > 0 && !flagged && !r.Plain:
		r.Target = strings.Join(names, " ")
	default:
		return r, ServerUsage
	}
	r.Change.Verb = r.Verb
	return r, ""
}

// ServerRefusal explains a refusal code. It is empty for a saved change.
func ServerRefusal(code, where string) string {
	if code == "" {
		return ""
	}
	text, ok := map[string]string{
		HostUnknown:        "That server isn't on " + where + " any more",
		HostBusyCode:       where + " is busy · try again",
		"no-tls":           "That server on " + where + " doesn't use TLS, so there is no certificate",
		"cert-unreachable": where + " couldn't read the certificate · check the server's address there",
		"offer-expired":    "Too long has passed since the certificate was shown · run /server cert again",
		"not-pinned":       "That server on " + where + " has no pinned certificate",
		HostChanged:        "It changed on " + where + " meanwhile · nothing was saved",
		HostLocked:         "Saved passwords are locked on " + where,
		HostStoreError:     "Passwords can't be saved or read on " + where + " · nothing was changed",
		HostHasChild:       underConnections(where),
		ServerNameTaken:    "A server with that name exists on " + where,
		ServerBadName:      "Use a name of up to 40 characters that doesn't start with - or /",
		ServerBadAddress:   "That address can't be used · WeeChat takes wss://host:port/api, others host[:port], and a host's server needs a public host name",
		ServerBadNick:      "That nickname can't be used",
		ServerBadJoin:      "List channels as -join=#one,#two",
		ServerBadAccount:   "That account name or password can't be used · bouncers need -account, and a guest gives it with its password",
		ServerNoNick:       "Add -nick=NICK",
		ServerUnsupported:  "Relays of your own are managed with /remote, and a network inside another goes with it",
		ServerBadType:      "A server keeps the type it was added with",
		ServerNeedsSecret:  "That needs its password again · add -password, and -account=NAME for a bouncer",
		ServerNeedsTLS:     "Injected needs TLS · leave out -notls",
		ServerNoAccount:    "That type has no account · leave out -account",
		ServerNoChannels:   "Only plain IRC servers take -join",
		ServerNoNickname:   "A WeeChat relay has its own nickname · leave out -nick",
		ServerTunnelled:    "That server is reached through SSH · change its address on " + where,
		ServerSaveFailed:   "The settings file on " + where + " couldn't be written · nothing was changed",
		ServerSecretLeft:   "The change was made, but an old saved password couldn't be deleted on " + where,
	}[code]
	if !ok {
		return where + " refused the change"
	}
	return text
}

// underConnections names the other computer only when there is one.
func underConnections(where string) string {
	text := "That is a bouncer with networks open · do it under Connections"
	if where != "this computer" {
		text += " on " + where
	}
	return text
}
