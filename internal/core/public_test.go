package core

import (
	"net"
	"net/netip"
	"testing"
)

func TestPublicAddresses(t *testing.T) {
	local := []netip.Prefix{netip.MustParsePrefix("93.184.216.0/24")}
	for _, ip := range []string{"127.0.0.1", "10.1.2.3", "172.16.0.1", "192.168.1.1", "169.254.1.1", "100.64.0.1", "100.100.100.100", "0.0.0.0", "224.0.0.1", "255.255.255.255", "198.18.0.1", "240.0.0.1",
		"::1", "::", "fe80::1", "fc00::1", "fd7a:115c:a1e0::1", "ff02::1", "::ffff:127.0.0.1", "::ffff:192.168.1.1", "64:ff9b::7f00:1", "2002:7f00:1::1", "93.184.216.34"} {
		if publicIP(netip.MustParseAddr(ip), local) {
			t.Error("allowed", ip)
		}
	}
	for _, ip := range []string{"8.8.8.8", "93.184.215.1", "2606:4700::1111"} {
		if !publicIP(netip.MustParseAddr(ip), local) {
			t.Error("refused", ip)
		}
	}
	for _, name := range []string{"localhost", "server", "127.0.0.1", "::1", "127.1", "0x7f.0x1", "irc.local", "nas.lan", "box.home", "a..b", "irc.ex ample.org", "irc.example.org/x", "user@irc.example.org"} {
		if PublicHostName(name) {
			t.Error("name allowed", name)
		}
	}
	if !PublicHostName("irc.libera.chat") || !PublicHostName("IRC.Example.ORG.") {
		t.Error("a public name refused")
	}
}

// The check is made where the connection is opened, bound or not.
func TestPublicOnlyTransportRefusesLoopback(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	for _, bind := range []string{"", "127.0.0.1"} {
		for _, host := range []string{"127.0.0.1", "localhost"} {
			dial, _, err := Transport(Profile{PublicOnly: true, BindAddress: bind})
			if err != nil {
				t.Fatal(err)
			}
			if conn, err := dial(t.Context(), "tcp", net.JoinHostPort(host, port)); err == nil {
				conn.Close()
				t.Error("connected to", host, "bound to", bind)
			}
		}
	}
	if _, _, err := Transport(Profile{PublicOnly: true, SSHHost: "jump"}); err == nil {
		t.Error("an SSH tunnel was allowed")
	}
}
