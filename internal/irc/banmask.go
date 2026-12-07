package irc

import (
	"errors"
	"net"
	"strings"
)

// BanMasks lists the ban styles in the order the menus show them.
var BanMasks = []struct{ Key, Label string }{
	{"host", "Host"},
	{"ident", "Ident"},
	{"nickhost", "Nick + host"},
	{"identhost", "Ident + host"},
	{"domain", "Domain"},
}

// BanMask builds a ban mask for nick in one of the BanMasks styles. info is
// what the roster knows about them. Every style except "nickhost" needs the
// ident or host, so a user the client hasn't seen a hostmask for yet gives an
// error rather than a mask that bans the wrong people.
func BanMask(style, nick string, info UserInfo) (string, error) {
	host, ident := info.Host, info.User
	if host == "" || ident == "" {
		return "", errors.New("host not known yet for " + nick + ", run Whois first")
	}
	switch style {
	case "host":
		return "*!*@" + host, nil
	case "ident":
		return "*!*" + ident + "@*", nil
	case "nickhost":
		return nick + "!*@" + host, nil
	case "identhost":
		return "*!" + ident + "@" + host, nil
	case "domain":
		return "*!*@" + domainOf(host), nil
	}
	return "", errors.New("unknown ban style " + style)
}

// domainOf turns host.domain.se into *.domain.se. IP addresses, cloaks
// (anything with a slash) and hosts with no subdomain have nothing to widen
// to, so they come back unchanged.
func domainOf(host string) string {
	if net.ParseIP(host) != nil || strings.ContainsAny(host, "/:") {
		return host
	}
	labels := strings.Split(host, ".")
	if len(labels) < 3 {
		return host
	}
	return "*." + strings.Join(labels[1:], ".")
}
