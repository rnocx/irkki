package webbridge

import (
	"context"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/rnocx/irkki/internal/certpin"
)

// Action describes a single operation. Name is a channel for join and a
// roster nickname for query. Read uses a cursor for the last visible line.
type Action struct {
	Kind                    string
	Network, Buffer, Target uint64
	Name                    string
	// Args holds what follows Name: a join key, a reason or mode parameters.
	// Only relay commands set it.
	Args string
}

type WhoisProvider interface {
	Whois(context.Context, Action) ([]string, error)
}

// Network is the published row of an open network, or zero.
type HostNetwork struct {
	ProfileID, Name, State string
	Network                uint64
}

// HostControl lets a relay connect and disconnect the host's saved networks.
// HostChange answers with a fixed code, empty when the change is under way.
type HostControl interface {
	HostNetworks(context.Context) ([]HostNetwork, error)
	HostChange(ctx context.Context, verb, profileID, channel string) (string, error)
}

// ServerChange adds, edits or removes one of the host's saved servers. A nil
// field is left as it is.
type ServerChange struct {
	// Verb is "add", "edit" or "remove". ProfileID names the server to edit or
	// remove.
	Verb, ProfileID string
	// Type is the kind of server to add: "" for IRC, soju, znc, weechat or
	// injected. A server keeps the type it was added with.
	Type                                   string
	Name, Address, Nick, Account, Password *string
	Join                                   *[]string
}

// HostServers lets a relay guest manage the host's saved servers. It answers
// with a fixed code, empty when the change was saved.
type HostServers interface {
	HostServer(context.Context, ServerChange) (string, error)
}

// Certificate is what a saved server presented to the host. Code is set instead
// when there is nothing to show.
type Certificate struct {
	Code   string
	Report certpin.Report
	Pinned string
	// Seen is the host's own note of the server as it was, handed back when the
	// certificate is pinned. It never leaves the host.
	Seen any
}

// HostCertificates lets a relay guest trust a certificate for one of the host's
// saved servers. The changes answer with a fixed code, empty when saved.
type HostCertificates interface {
	HostCertificate(ctx context.Context, profileID string) (Certificate, error)
	HostPin(ctx context.Context, profileID string, seen any, f certpin.Fingerprint) (string, error)
	HostUnpin(ctx context.Context, profileID string) (string, error)
}

// HostReporter describes the relay listener to a guest.
type HostReporter interface {
	HostList(context.Context) ([]string, error)
}

type Controller interface {
	Act(context.Context, Action) error
}

// Conservative syntax also keeps relay arguments free of options, keys and
// multi-channel lists. A nickname may hold a backslash, which WeeChat reads as
// an escape, so relayed commands are checked again with CommandSafe.
var channelName = regexp.MustCompile("^[#&][\\p{L}\\p{M}\\p{N}._+~#/|`^!\\[\\]{}-]{1,63}$")
var queryName = regexp.MustCompile("^[a-zA-Z_\\[\\]{}^~|`\\\\][a-zA-Z0-9_\\[\\]{}^~|`\\\\-]{0,63}$")

// CommandSafe reports whether text can go into a WeeChat command line, which
// expands variables and may split a line on separators.
func CommandSafe(text string) bool { return !strings.ContainsAny(text, ";$\\") }

func ValidChannel(name string) bool { return channelName.MatchString(name) }

func (m Action) Valid() bool {
	if m.Network == 0 || m.Target == 0 || m.Args != "" {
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
	if m.Kind != "topic" || m.Args != "" || m.Buffer == 0 || len(m.Name) > 350 {
		return false
	}
	text := strings.TrimSpace(m.Name)
	return text == m.Name && (Send{Network: m.Network, Buffer: m.Buffer, Target: m.Target, Text: text}).Valid() &&
		(text == "-" || !strings.ContainsAny(text[:1], "-#&!+")) && !strings.ContainsAny(text, ";$\\")
}

var (
	modeChange = regexp.MustCompile(`^[+-]?[a-zA-Z][a-zA-Z+-]{0,31}$`)
	// An OTR fingerprint or a Signal safety number, spaces allowed.
	fingerprint = regexp.MustCompile(`^[0-9A-Fa-f][0-9A-Fa-f ]{38,80}$`)
	banMask     = regexp.MustCompile(`^[^\s,:-][^\s,]{0,199}$`)
)

// Extended reports whether m is a command form that only relay guests may use.
// The browser client is limited to Valid.
func (m Action) Extended() bool {
	switch m.Kind {
	case "away", "invite", "mode", "notice", "ban", "unban", "ctcp", "otr", "service", "close":
		return true
	case "join", "kick":
		return m.Args != ""
	case "part":
		return m.Name != "" || m.Args != ""
	}
	return false
}

// ValidRelayCommand checks the syntax of an Extended action.
func (m Action) ValidRelayCommand() bool {
	if !m.Extended() || m.Network == 0 || m.Buffer == 0 || m.Target == 0 ||
		len(m.Args) > 350 || m.Args != strings.TrimSpace(m.Args) || !utf8.ValidString(m.Args) ||
		strings.ContainsFunc(m.Args, unicode.IsControl) || strings.ContainsAny(m.Args, "\u2028\u2029") {
		return false
	}
	channel, nick := channelName.MatchString(m.Name), queryName.MatchString(m.Name)
	switch m.Kind {
	case "join":
		return channel && !strings.ContainsAny(m.Args, " ,") && !strings.HasPrefix(m.Args, ":")
	case "part":
		return m.Name == "" || channel
	case "kick":
		return nick
	case "close":
		return m.Name == "" && m.Args == ""
	case "away":
		return m.Name == ""
	case "service":
		return nick && strings.HasSuffix(strings.ToLower(m.Name), "serv") && m.Args != ""
	case "otr":
		switch m.Name {
		case "status":
			return m.Args == ""
		case "start":
			return m.Args == "" || m.Args == "otr" || m.Args == "signal"
		case "verify":
			return fingerprint.MatchString(m.Args)
		}
		return false
	case "invite":
		return nick && (m.Args == "" || channelName.MatchString(m.Args))
	case "ban", "unban":
		return banMask.MatchString(m.Name) && m.Args == ""
	case "ctcp":
		return nick && (m.Args == "VERSION" || m.Args == "PING" || m.Args == "TIME")
	case "notice":
		return (channel || nick) && m.Args != ""
	case "mode":
		if m.Name != "" && !channel && !nick {
			return false
		}
		for i, field := range strings.Fields(m.Args) {
			if i == 0 && !modeChange.MatchString(field) || strings.HasPrefix(field, ":") {
				return false
			}
		}
		return true
	}
	return false
}

// ReplyProvider runs an action and returns what the server said about it.
type ReplyProvider interface {
	ActReplies(context.Context, Action) ([]string, error)
}

// Replies reports whether a command of this kind is answered by the server.
func Replies(kind string) bool {
	switch kind {
	case "op", "deop", "voice", "devoice", "kick", "ban", "unban", "mode", "invite", "ctcp", "service":
		return true
	}
	return false
}
