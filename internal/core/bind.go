package core

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"strings"
	"time"
)

// A bind address chooses which local address a connection leaves from, for a
// host with several. It is either an IP address ("203.0.113.5", "2001:db8::5")
// or the name of a network interface ("eth1"), which stands for the unicast
// addresses it has right now.
//
// Binding never falls back: if the chosen address can't reach the server the
// connection fails, rather than quietly leaving from another address.

// ValidateBind checks a bind address without connecting. Empty means "let the
// system choose".
func ValidateBind(spec string) error {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil
	}
	if strings.ContainsAny(spec, " \t\r\n\x00") || strings.HasPrefix(spec, "-") {
		return errors.New("bind address must be an IP address or interface name")
	}
	if _, err := netip.ParseAddr(spec); err == nil {
		return nil
	}
	if _, err := net.InterfaceByName(spec); err != nil {
		return fmt.Errorf("%q is neither an IP address nor a network interface on this machine", spec)
	}
	return nil
}

// BindIPs lists the local addresses a bind address stands for, IPv4 first.
// An IP address stands for itself; an interface for its usable addresses
// (link-local ones are skipped: they can't reach a server).
func BindIPs(spec string) ([]net.IP, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, nil
	}
	if a, err := netip.ParseAddr(spec); err == nil {
		return []net.IP{net.IP(a.Unmap().AsSlice())}, nil
	}
	iface, err := net.InterfaceByName(spec)
	if err != nil {
		return nil, fmt.Errorf("bind interface %q: %w", spec, err)
	}
	addrs, err := iface.Addrs()
	if err != nil {
		return nil, fmt.Errorf("bind interface %q: %w", spec, err)
	}
	var ips []net.IP
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && !n.IP.IsLinkLocalUnicast() && !n.IP.IsMulticast() && !n.IP.IsUnspecified() {
			ips = append(ips, n.IP)
		}
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("bind interface %q has no usable address", spec)
	}
	sort.SliceStable(ips, func(i, j int) bool { return ips[i].To4() != nil && ips[j].To4() == nil })
	return ips, nil
}

// BindDialer dials from the given local address. With an interface that has
// several addresses it tries each in turn (Go skips ones of the wrong family for
// the target), and it returns an error if none works.
func BindDialer(spec string) (func(context.Context, string, string) (net.Conn, error), error) {
	if strings.TrimSpace(spec) == "" {
		return nil, nil
	}
	if err := ValidateBind(spec); err != nil {
		return nil, err
	}
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		ips, err := BindIPs(spec) // looked up per dial: addresses change
		if err != nil {
			return nil, err
		}
		var failures []string
		for _, ip := range ips {
			d := net.Dialer{Timeout: 15 * time.Second, LocalAddr: &net.TCPAddr{IP: ip}}
			conn, err := d.DialContext(ctx, network, address)
			if err == nil {
				return conn, nil
			}
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			failures = append(failures, ip.String()+": "+err.Error())
		}
		return nil, fmt.Errorf("cannot connect from bind address %s: %s", spec, strings.Join(failures, "; "))
	}, nil
}

// BindSSH is the single local IP handed to OpenSSH's -b option.
func BindSSH(spec string) (string, error) {
	ips, err := BindIPs(spec)
	if err != nil || len(ips) == 0 {
		return "", err
	}
	return ips[0].String(), nil
}
