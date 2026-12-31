package core

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
	"syscall"
	"time"
)

// A server that a relay guest added or moved may only be reached on the public
// internet, so a guest can't use this computer to reach its own network.

var errNotPublic = errors.New("the server's address isn't a public one")

// Ranges that are not on the public internet, beyond what netip reports.
var notPublic = func() []netip.Prefix {
	var out []netip.Prefix
	for _, text := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24",
		"198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		// Unassigned, and ranges that carry an IPv4 address inside.
		"::/96", "64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "2001::/32", "2001:db8::/32", "2002::/16", "fec0::/10",
	} {
		out = append(out, netip.MustParsePrefix(text))
	}
	return out
}()

// publicIP reports whether an address is out on the internet and not one of
// local, the networks this computer is attached to.
func publicIP(ip netip.Addr, local []netip.Prefix) bool {
	ip = ip.Unmap().WithZone("")
	if !ip.IsValid() || !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	for _, list := range [][]netip.Prefix{notPublic, local} {
		for _, p := range list {
			if p.Contains(ip) {
				return false
			}
		}
	}
	return true
}

func localPrefixes() ([]netip.Prefix, error) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	var out []netip.Prefix
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok {
			if ip, ok := netip.AddrFromSlice(n.IP); ok {
				bits, _ := n.Mask.Size()
				ip = ip.Unmap()
				if p, err := ip.Prefix(min(bits, ip.BitLen())); err == nil {
					out = append(out, p)
				}
			}
		}
	}
	return out, nil
}

// publicOnly is a net.Dialer control. It sees each address after the name has
// been resolved, so a name that points somewhere private is caught.
func publicOnly(_ context.Context, _, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return errNotPublic
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return errNotPublic
	}
	local, err := localPrefixes()
	if err != nil || !publicIP(ip, local) {
		return errNotPublic
	}
	return nil
}

// PublicHostName reports whether text is a host name a relay guest may give: a
// name, not an IP address, and not one that only means something locally.
func PublicHostName(text string) bool {
	text = strings.TrimSuffix(strings.ToLower(text), ".")
	labels := strings.Split(text, ".")
	if len(text) > 253 || len(labels) < 2 || net.ParseIP(text) != nil {
		return false
	}
	for _, label := range labels {
		if label == "" || len(label) > 63 || strings.Trim(label, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
			return false
		}
	}
	switch last := labels[len(labels)-1]; {
	case strings.Trim(last, "0123456789") == "", strings.HasPrefix(last, "0x"):
		return false // another way of writing an IP address
	case last == "local" || last == "localhost" || last == "internal" || last == "lan" || last == "home" || last == "arpa":
		return false
	}
	return true
}

func publicDialer(bind string) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		var locals []net.IP
		if strings.TrimSpace(bind) != "" {
			ips, err := BindIPs(bind)
			if err != nil {
				return nil, err
			}
			locals = ips
		}
		if len(locals) == 0 {
			locals = []net.IP{nil}
		}
		var failure error
		for _, ip := range locals {
			d := net.Dialer{Timeout: 15 * time.Second, ControlContext: publicOnly}
			if ip != nil {
				d.LocalAddr = &net.TCPAddr{IP: ip}
			}
			conn, err := d.DialContext(ctx, network, address)
			if err == nil {
				return conn, nil
			}
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			failure = err
		}
		return nil, failure
	}
}
