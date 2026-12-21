package session

import (
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/core"
)

func TestSojuDiscoveryCreatesChildNetworks(t *testing.T) {
	srv := newFakeServer(t, "sasl soju.im/bouncer-networks")
	srv.mu.Lock()
	srv.onLine = func(s *fakeServer, line string) {
		if line == "BOUNCER LISTNETWORKS" {
			s.send(":irc.test BOUNCER NETWORK 7 name=Libera;state=connected;host=irc.libera.chat;nickname=tester")
			s.send(":irc.test BOUNCER NETWORK 8 name=OFTC;state=disconnected")
		}
	}
	srv.mu.Unlock()
	m := NewManager()
	p := testProfile(srv)
	p.Bouncer, p.Channels, p.SASLUser = "soju", nil, "u"
	m.Lock()
	parent := m.Connect(p, "secret", "")
	m.Unlock()
	t.Cleanup(m.Shutdown)
	waitFor(t, m, "children", func() bool { return len(m.Children(parent)) == 2 })
	m.Lock()
	defer m.Unlock()
	libera := m.Network("t1/soju/7")
	if libera == nil || libera.Parent != parent || libera.Profile.NetworkID != "7" || libera.Profile.Name != "Test / Libera" {
		t.Fatalf("child: %+v", libera)
	}
	if libera.UpstreamState != "connected" || m.Network("t1/soju/8").UpstreamState != "disconnected" {
		t.Error("upstream state not recorded")
	}
	if libera.Secret != "secret" || libera.Profile.RememberPassword {
		t.Error("child must inherit the in-memory secret and never persist it")
	}
	if !strings.Contains(entries(parent, "Server"), "Bouncer network: Libera") {
		t.Errorf("discovery not reported in Server: %q", entries(parent, "Server"))
	}

	// A network the bouncer withdraws disappears, and stays gone when dismissed.
	var removed []string
	m.OnNetworkRemoved = func(n *Network) { removed = append(removed, n.ID) }
	parent.bouncerMessage(mustParse(t, ":irc.test BOUNCER NETWORK 8 *"))
	if m.Network("t1/soju/8") != nil || len(removed) != 1 {
		t.Errorf("withdrawn network still listed: removed=%v", removed)
	}
	_ = core.Profile{}
}

func TestZNCDiscoveryReadsStatusTable(t *testing.T) {
	srv := newFakeServer(t, "sasl")
	srv.mu.Lock()
	srv.onLine = func(s *fakeServer, line string) {
		if strings.HasPrefix(line, "PRIVMSG *status :ListNetworks") {
			s.send(":*status!znc@znc.in NOTICE tester :| Network | On IRC | IRC Server | IRC User | Channels |")
			s.send(":*status!znc@znc.in NOTICE tester :| libera  | Yes    | irc.libera.chat | tester | 3 |")
			s.send(":*status!znc@znc.in NOTICE tester :| oftc    | No     | irc.oftc.net | tester | 1 |")
		}
	}
	srv.mu.Unlock()
	m := NewManager()
	p := testProfile(srv)
	p.Bouncer, p.Channels, p.SASLUser = "znc", nil, "u"
	m.Lock()
	parent := m.Connect(p, "secret", "")
	m.Unlock()
	t.Cleanup(m.Shutdown)
	waitFor(t, m, "children", func() bool { return len(m.Children(parent)) == 2 })
	m.Lock()
	defer m.Unlock()
	if c := m.Network("t1/libera"); c == nil || c.Profile.NetworkID != "libera" || c.Profile.Bouncer != "znc" {
		t.Errorf("znc child: %+v", c)
	}
	if strings.Contains(entries(parent, "Server"), "oftc") && !strings.Contains(entries(parent, "Server"), "*status") {
		t.Error("status rows should not be mistaken for chat")
	}
}
