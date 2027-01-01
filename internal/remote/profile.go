package remote

import (
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/injected"
	"github.com/rnocx/irkki/internal/webbridge"
)

// What a saved server is and how /server changes one, shared by both apps.

// ServerType names the kind of saved server a profile is, or "" for one that
// /server leaves alone: a relay of your own, or a network inside another.
func ServerType(p core.Profile) string {
	switch {
	case p.ParentID != "":
		return ""
	case p.Backend == "weechat" && p.Bouncer == "":
		return "weechat"
	case p.Backend == "injected-api" && p.Bouncer == "":
		return "injected"
	case p.Backend != "" && p.Backend != "irc":
		return ""
	case p.Bouncer == "soju" || p.Bouncer == "znc":
		return p.Bouncer
	case p.Bouncer == "":
		return "irc"
	}
	return ""
}

func plainWord(text string, limit int) bool {
	return text != "" && len(text) <= limit && !strings.ContainsFunc(text, func(r rune) bool { return r <= ' ' || r == 0x7f || r == ',' })
}

// ServerAddress completes and checks host[:port]. A guest may only give a host
// name on the public internet.
func ServerAddress(text string, plain, guest bool) (string, bool) {
	host, port, err := net.SplitHostPort(text)
	if err != nil {
		host, port = strings.Trim(text, "[]"), "6697"
		if plain {
			port = "6667"
		}
		if strings.Contains(host, ":") && net.ParseIP(host) == nil {
			return "", false
		}
	}
	number, err := strconv.Atoi(port)
	if err != nil || number < 1 || number > 65535 || !plainWord(host, 253) || strings.ContainsAny(host, "/@?#%") || guest && !core.PublicHostName(host) {
		return "", false
	}
	return net.JoinHostPort(host, port), true
}

// WeeChatAddress completes a relay URL, or host[:port][/path], and says whether
// it is without TLS. plain is -notls. wasPlain is how the server is set now,
// which decides only when no scheme is typed.
func WeeChatAddress(text string, plain, wasPlain, guest bool) (string, bool, bool) {
	if !strings.Contains(text, "://") {
		scheme := "wss://"
		if plain || wasPlain {
			scheme = "ws://"
		}
		u, err := url.Parse(scheme + text)
		if err != nil || u.Hostname() == "" {
			return "", false, false
		}
		if u.Port() == "" {
			u.Host = net.JoinHostPort(u.Hostname(), "9001")
		}
		if u.Path == "" || u.Path == "/" {
			u.Path = "/api"
		}
		text = u.String()
	}
	u, err := url.Parse(text)
	if err != nil || !plainWord(text, 512) || u.Scheme != "ws" && u.Scheme != "wss" || u.Hostname() == "" ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery || plain && u.Scheme != "ws" ||
		guest && (u.Scheme != "wss" || !core.PublicHostName(u.Hostname())) {
		return "", false, false
	}
	if port := u.Port(); port != "" {
		if number, err := strconv.Atoi(port); err != nil || number < 1 || number > 65535 {
			return "", false, false
		}
	}
	return u.String(), u.Scheme == "ws", true
}

func injectedAddress(text string, guest bool) (string, bool) {
	address, err := injected.NormalizeAddress(text, false)
	if err != nil {
		return "", false
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil || guest && !core.PublicHostName(host) {
		return "", false
	}
	return address, true
}

// EditedServer applies a change to a profile. old is empty for a new one.
func EditedServer(old core.Profile, c webbridge.ServerChange, plain, guest bool, newID string) (core.Profile, string) {
	p := old
	adding := old.ID == ""
	kind := ServerType(old)
	address := c.Address
	if adding {
		if kind = c.Type; kind == "" {
			kind = "irc"
		}
		if c.Name == nil || address == nil && kind != "injected" {
			return p, ServerBadName
		}
		p = core.Profile{ID: newID, DisableTLS: plain, Reconnect: true, PublicOnly: guest}
		switch kind {
		case "irc":
		case "soju", "znc":
			p.Bouncer = kind
		case "weechat":
			p.Backend = kind
		case "injected":
			p.Backend = "injected-api"
			if address == nil {
				usual := "injected-irc.com:443"
				address = &usual
			}
		default:
			return p, ServerBadType
		}
	} else if kind == "" {
		return p, ServerUnsupported
	} else if c.Type != "" {
		return p, ServerBadType
	}
	// Bouncers and IRC sign in with an account. The others have only a
	// password or token.
	accounts := kind == "irc" || kind == "soju" || kind == "znc"
	switch {
	case !accounts && c.Account != nil:
		return p, ServerNoAccount
	case kind != "irc" && c.Join != nil:
		return p, ServerNoChannels
	case kind == "weechat" && c.Nick != nil:
		return p, ServerNoNickname
	case kind == "injected" && plain:
		return p, ServerNeedsTLS
	}
	if c.Name != nil {
		name := OneSpaced(*c.Name)
		if name == "" || name != *c.Name || len(name) > 40 || strings.HasPrefix(name, "-") || strings.HasPrefix(name, "/") {
			return p, ServerBadName
		}
		p.Name = name
	}
	if address != nil {
		var next string
		var ok bool
		unencrypted := p.DisableTLS
		switch kind {
		case "weechat":
			next, unencrypted, ok = WeeChatAddress(*address, plain, old.DisableTLS && !guest, guest)
		case "injected":
			next, ok = injectedAddress(*address, guest)
		default:
			next, ok = ServerAddress(*address, plain || old.DisableTLS && !guest, guest)
		}
		if !ok {
			return p, ServerBadAddress
		}
		if next != old.Address && !adding {
			if guest {
				// The name would be looked up at the far end of a tunnel.
				if old.SSHHost != "" {
					return p, ServerTunnelled
				}
				p.DisableTLS, p.TLSName, p.CAFile = false, "", ""
				// Even one written by hand, which names no address.
				p.Unpin()
			}
			p.PublicOnly = guest
		}
		p.Address = next
		if kind == "weechat" {
			p.DisableTLS = unencrypted
		}
	}
	if c.Nick != nil {
		if !plainWord(*c.Nick, 32) || strings.ContainsAny(*c.Nick, ":!@") {
			return p, ServerBadNick
		}
		p.Nick = *c.Nick
	}
	if c.Account != nil {
		if *c.Account != "" && (!plainWord(*c.Account, 64) || strings.Contains(*c.Account, ":") || kind != "irc" && strings.Contains(*c.Account, "/")) {
			return p, ServerBadAccount
		}
		p.SASLUser = *c.Account
	}
	if c.Join != nil {
		if len(*c.Join) > 32 {
			return p, ServerBadJoin
		}
		for _, channel := range *c.Join {
			if !IsChannelName(channel) || !webbridge.ValidChannel(channel) {
				return p, ServerBadJoin
			}
		}
		p.Channels = slices.Clone(*c.Join)
	}
	password := c.Password != nil && *c.Password != ""
	// A guest's password comes with its account, or an account saved here
	// could be paired with it and sent to the guest's address.
	if guest && password && accounts && c.Account == nil {
		return p, ServerBadAccount
	}
	// A guest must bring what a new address or account signs in with.
	// Otherwise the next connect here would ask this computer's user for their
	// password and send it there.
	if guest && !password && (adding || p.Address != old.Address || p.SASLUser != old.SASLUser) {
		if kind != "irc" {
			return p, ServerNeedsSecret
		}
		p.SASLUser = "" // plain IRC can do without one, and then nothing asks
	}
	switch {
	case (kind == "soju" || kind == "znc") && p.SASLUser == "":
		return p, ServerBadAccount
	case adding && kind != "irc" && !password:
		return p, ServerNeedsSecret
	case password && (accounts && p.SASLUser == "" || len(*c.Password) > 4096 || strings.ContainsAny(*c.Password, "\r\n\x00")):
		return p, ServerBadAccount
	}
	if !accounts && p.Nick == "" {
		p.Nick = "irkki"
	}
	// A saved password belongs to the server and account it was typed for. It
	// is never carried over to another.
	switch {
	case password:
		p.RememberPassword, p.Password = true, ""
	case accounts && p.SASLUser == "" || p.Address != old.Address || p.SASLUser != old.SASLUser:
		p.RememberPassword, p.Password = false, ""
	}
	return p, ""
}

// SameConnection compares what decides where a connection goes and how it
// signs in. Read positions and the like change while a form is open.
func SameConnection(x, y core.Profile) bool {
	return x.Name == y.Name && x.Address == y.Address && x.Nick == y.Nick && x.SASLUser == y.SASLUser && x.DisableTLS == y.DisableTLS &&
		x.Backend == y.Backend && x.Bouncer == y.Bouncer && x.PublicOnly == y.PublicOnly && x.RememberPassword == y.RememberPassword &&
		x.Password == y.Password && x.TLSName == y.TLSName && x.TLSPin == y.TLSPin && x.TLSPinFor == y.TLSPinFor && x.CAFile == y.CAFile && x.SSHHost == y.SSHHost
}

// CopyServerEdit puts what EditedServer changed onto a profile as it is saved
// now, so read markers and buffer settings stay as they are.
func CopyServerEdit(saved, p core.Profile, join bool) core.Profile {
	saved.Name, saved.Address, saved.Nick, saved.SASLUser = p.Name, p.Address, p.Nick, p.SASLUser
	saved.DisableTLS, saved.TLSName, saved.CAFile, saved.PublicOnly = p.DisableTLS, p.TLSName, p.CAFile, p.PublicOnly
	saved.TLSPin, saved.TLSPinFor = p.TLSPin, p.TLSPinFor
	saved.RememberPassword, saved.Password = p.RememberPassword, p.Password
	if join {
		saved.Channels = p.Channels
	}
	return saved
}

// DroppedKey is the saved password a change leaves behind, or "". It must be
// one that can be deleted.
func DroppedKey(old, p core.Profile) string {
	if old.RememberPassword && (!p.RememberPassword || core.CredentialKey(old, false) != core.CredentialKey(p, false)) {
		return core.CredentialKey(old, false)
	}
	return ""
}

// ServerKeys are the saved passwords removed with a server.
func ServerKeys(p core.Profile) []string {
	var keys []string
	if p.RememberPassword {
		keys = append(keys, core.CredentialKey(p, false))
	}
	if p.RememberSSH {
		keys = append(keys, core.CredentialKey(p, true))
	}
	return keys
}
