package core

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/irc"
)

func TestNetworkDiagnosticReport(t *testing.T) {
	p := Profile{Name: "private profile", Nick: "privateNick", Address: "https://person:token@relay.example.org:443/private/path?key=secret", Password: "password", SSHHost: "bastion", SSHSecret: "passphrase", Channels: []string{"#private"}, Backend: "weechat"}
	var d Diagnostics
	d.Dial()
	d.Connected(nil)
	d.End(nil, errors.New("private authentication detail"))
	d.Retry(time.Second)
	d.Connected(nil)
	d.last.Capabilities = []string{"batch", "untrusted=privateNick"}
	s := d.Snapshot(p, nil, true, p.Nick, 1)
	report := s.Report()
	if !strings.Contains(report, "relay.example.org:443") || !strings.Contains(report, "batch") || s.Reconnects != 1 {
		t.Fatal(report)
	}
	for _, value := range []string{"private", "person", "token", "secret", "password", "bastion", "passphrase", "untrusted", "Connecting"} {
		if strings.Contains(report, value) {
			t.Fatal(value, report)
		}
	}
	if strings.Contains(s.ServerLog(), "authentication detail") {
		t.Fatal("raw error in diagnostic log")
	}
	for _, addr := range []string{"192.0.2.1:6697", "[2001:db8::1]:6697", "https://192.0.2.1/api?token=secret"} {
		p.Address = addr
		if !strings.Contains(d.Snapshot(p, nil, true, p.Nick, 1).Report(), "Server: omitted") {
			t.Fatal(addr)
		}
	}
}

func TestNetworkDiagnosticHistory(t *testing.T) {
	var d Diagnostics
	for i := 0; i < 60; i++ {
		d.Dial()
	}
	if len(d.log) != 40 {
		t.Fatal(len(d.log))
	}
	now := time.Now()
	d.last = irc.LinkStats{Transport: "TLS 1.3", History: true, LastReply: now, Samples: []irc.PingSample{
		{At: now, RTT: 40 * time.Millisecond}, {At: now, Missed: true}, {At: now, RTT: 1500 * time.Millisecond},
	}}
	s := d.Snapshot(Profile{}, nil, true, "me", 3)
	if s.Latency != "1500 ms" || s.Status != "High latency" || s.History != "Available" || !strings.Contains(s.Sparkline(), "×") || s.PingSummary() != "Low 40 ms · peak 1500 ms · 1 missed" {
		t.Fatal(s)
	}
	d.End(nil, errors.New("lost"))
	offline := d.Snapshot(Profile{}, nil, false, "me", 3)
	if offline.Latency != "—" || offline.Status != "Offline" || len(offline.Samples) != 3 {
		t.Fatal(offline)
	}
}
