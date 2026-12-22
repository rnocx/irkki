package injected

import (
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// NormalizeAddress turns what a user typed for an Injected server into
// host:port. It accepts host, host:port and the API base URL the developer
// pages show (https://host/api/v1). The scheme used on the wire still follows
// the TLS setting, so an http:// URL never downgrades a TLS profile.
func NormalizeAddress(address string, allowPlain bool) (string, error) {
	invalid := errors.New("enter Injected host:port or API URL, normally injected-irc.com:443")
	address = strings.TrimSpace(address)
	if strings.ContainsAny(address, "\r\n\x00% ") {
		return "", invalid
	}
	if !strings.Contains(address, "://") {
		address = "//" + address
	}
	u, err := url.Parse(address)
	if err != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Hostname() == "" {
		return "", invalid
	}
	if u.Scheme != "" && u.Scheme != "https" && u.Scheme != "http" {
		return "", invalid
	}
	switch strings.TrimRight(u.Path, "/") {
	case "", "/api", "/api/v1":
	default:
		return "", invalid
	}
	port := u.Port()
	if port == "" {
		if strings.HasSuffix(u.Host, ":") {
			return "", invalid
		}
		port = "443"
		if allowPlain {
			port = "80"
		}
	}
	number, err := strconv.Atoi(port)
	if err != nil || number < 1 || number > 65535 {
		return "", invalid
	}
	if !allowPlain && number == 80 {
		return "", errors.New("Injected API tokens require TLS")
	}
	return net.JoinHostPort(u.Hostname(), port), nil
}
