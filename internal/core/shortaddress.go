package core

import (
	"net/url"
	"strings"
	"unicode"
)

// ShortAddress is an address cut to width for a password prompt. A URL ends in
// a path, which whoever chose it can word like another host, so only its scheme
// and host are shown. The end of a host names the domain it belongs to, so most
// of that is kept when the middle is cut out.
func ShortAddress(address string, width int) string {
	if u, err := url.Parse(address); err == nil && strings.Contains(address, "://") {
		address = u.Scheme + "://" + u.Host
	}
	r := []rune(strings.Map(func(c rune) rune {
		if unicode.IsPrint(c) {
			return c
		}
		return -1
	}, address))
	if len(r) <= width {
		return string(r)
	}
	head := width / 4
	return string(r[:head]) + "…" + string(r[len(r)-(width-head-1):])
}
