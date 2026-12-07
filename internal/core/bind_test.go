package core

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

func loopbackName(t *testing.T) string {
	t.Helper()
	ifaces, _ := net.Interfaces()
	for _, i := range ifaces {
		if i.Flags&net.FlagLoopback != 0 && i.Flags&net.FlagUp != 0 {
			return i.Name
		}
	}
	t.Skip("no loopback interface")
	return ""
}

func TestValidateBind(t *testing.T) {
	for _, ok := range []string{"", "  ", "127.0.0.1", "::1", "2001:db8::5", loopbackName(t)} {
		if err := ValidateBind(ok); err != nil {
			t.Errorf("ValidateBind(%q): %v", ok, err)
		}
	}
	for _, bad := range []string{"no-such-iface0", "-b", "1.2.3.4 5", "300.1.1.1x"} {
		if ValidateBind(bad) == nil {
			t.Errorf("ValidateBind(%q) accepted", bad)
		}
	}
}

func TestBindIPsForAddressAndInterface(t *testing.T) {
	if ips, err := BindIPs("127.0.0.1"); err != nil || len(ips) != 1 || !ips[0].Equal(net.ParseIP("127.0.0.1")) {
		t.Fatalf("address: %v %v", ips, err)
	}
	ips, err := BindIPs(loopbackName(t))
	if err != nil || len(ips) == 0 {
		t.Fatalf("interface: %v %v", ips, err)
	}
	for i, ip := range ips {
		if ip.To4() == nil && i < len(ips)-1 && ips[i+1].To4() != nil {
			t.Fatal("IPv4 addresses must come first")
		}
	}
	if ips, err := BindIPs(""); ips != nil || err != nil {
		t.Fatal("empty bind means system choice")
	}
}

func TestBindDialerLeavesFromTheChosenAddress(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	defer l.Close()
	seen := make(chan string, 1)
	go func() {
		c, err := l.Accept()
		if err == nil {
			seen <- c.RemoteAddr().(*net.TCPAddr).IP.String()
			c.Close()
		}
	}()
	for _, spec := range []string{"127.0.0.1", loopbackName(t)} {
		dial, err := BindDialer(spec)
		if err != nil || dial == nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		c, err := dial(ctx, "tcp", l.Addr().String())
		cancel()
		if err != nil {
			t.Fatalf("%s: %v", spec, err)
		}
		c.Close()
		if got := <-seen; got != "127.0.0.1" {
			t.Fatalf("%s: server saw %s", spec, got)
		}
		go func() {
			c, err := l.Accept()
			if err == nil {
				seen <- c.RemoteAddr().(*net.TCPAddr).IP.String()
				c.Close()
			}
		}()
	}
}

// A bind address that isn't ours must fail, never fall back to the default route.
func TestBindDialerFailsClosed(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	defer l.Close()
	dial, err := BindDialer("192.0.2.77") // TEST-NET-1: never a local address
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	c, err := dial(ctx, "tcp", l.Addr().String())
	if err == nil {
		c.Close()
		t.Fatal("connected from an address this machine doesn't have")
	}
	if !strings.Contains(err.Error(), "192.0.2.77") {
		t.Fatalf("error should name the bind address: %v", err)
	}
}

func TestTransportBindAndInheritance(t *testing.T) {
	if _, _, err := Transport(Profile{BindAddress: "no-such-iface0"}); err == nil {
		t.Fatal("bad bind address accepted")
	}
	dial, _, err := Transport(Profile{BindAddress: "127.0.0.1"})
	if err != nil || dial == nil {
		t.Fatalf("bind should produce a dialer: %v", err)
	}
	if dial, _, err := Transport(Profile{}); err != nil || dial != nil {
		t.Fatal("no bind and no SSH keeps the default dialer")
	}
	parent := Profile{BindAddress: "127.0.0.1"}
	var child Profile
	InheritTransport(parent, &child)
	if child.BindAddress != "127.0.0.1" || SameTransport(parent, Profile{}) {
		t.Fatal("bouncer children inherit the bind address and it counts as transport")
	}
}
