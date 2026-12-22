package core

import (
	"strings"
	"testing"
	"time"
)

func TestValidNetworkToken(t *testing.T) {
	for _, ok := range []string{"1", "libera", "my-net_2"} {
		if !ValidNetworkToken(ok) {
			t.Errorf("rejected %q", ok)
		}
	}
	for _, bad := range []string{"", "a b", "a/b", "a:b", "a\nb", "a\x00", strings.Repeat("x", 129)} {
		if ValidNetworkToken(bad) {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestParseSojuNetwork(t *testing.T) {
	n, ok := ParseSojuNetwork([]string{"NETWORK", "7", "name=Libera;state=connected;host=irc.example;port=6697;tls=1;nickname=me"})
	if !ok || n.ID != "7" || n.Name != "Libera" || n.State != "connected" || n.Host != "irc.example" || n.Port != 6697 || !n.TLS || n.Nickname != "me" || n.Removed {
		t.Fatalf("%+v %v", n, ok)
	}
	if n, ok = ParseSojuNetwork([]string{"network", "7", "state=x"}); !ok || n.Name != "7" {
		t.Fatalf("name should default to id: %+v", n)
	}
	if n, ok = ParseSojuNetwork([]string{"NETWORK", "7", "*"}); !ok || !n.Removed {
		t.Fatalf("%+v", n)
	}
	for _, bad := range [][]string{{"NETWORK", "7"}, {"OTHER", "7", "x"}, {"NETWORK", "a:b", "x"}, {"NETWORK", "", "x"}} {
		if _, ok := ParseSojuNetwork(bad); ok {
			t.Errorf("accepted %v", bad)
		}
	}
}

func TestParseZNCNetworks(t *testing.T) {
	rows := []string{"+---+", "| Network | On IRC | IRC Server | IRC User | Channels |", "| libera | Yes | irc.libera.chat | nick | 3 |", "| oftc | No | - | nick | 0 |", "| libera | Yes | dup | nick | 3 |"}
	got := ParseZNCNetworks(rows)
	if len(got) != 2 || got[0].Name != "libera" || got[0].State != "connected" || got[1].State != "disconnected" {
		t.Fatalf("%+v", got)
	}
	if !ValidZNCNetworkTable(rows) || ValidZNCNetworkTable([]string{"nothing useful"}) {
		t.Fatal("table header detection")
	}
}

func TestChildProfile(t *testing.T) {
	at := time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)
	parent := Profile{ID: "p", Name: "Home", RememberPassword: true, RememberSSH: true, SSHHost: "jump", Channels: []string{"#x"},
		NetworkSettings: map[string]BufferSettings{"7": {Order: []string{"#a"}, Closed: map[string]bool{"#b": true}, Read: map[string]time.Time{"#a": at}}}}
	c := ChildProfile(parent, SojuChildID("p", "7"), "7", "Libera")
	if c.ID != "p/soju/7" || c.ParentID != "p" || c.NetworkID != "7" || c.Name != "Home / Libera" || c.Channels != nil {
		t.Fatalf("%+v", c)
	}
	if c.RememberPassword || c.RememberSSH || c.SSHHost != "jump" {
		t.Fatalf("credentials/route: %+v", c)
	}
	if len(c.BufferOrder) != 1 || !c.ClosedBuffers["#b"] || !c.ReadMarkers["#a"].Equal(at) {
		t.Fatalf("settings: %+v", c)
	}
	c.ReadMarkers["#a"] = time.Time{}
	if parent.NetworkSettings["7"].Read["#a"].IsZero() {
		t.Fatal("child shares the parent's read-marker map")
	}
}

func TestSojuChangeNotificationKeepsOtherAttributes(t *testing.T) {
	n, ok := ApplySojuNetwork(DiscoveredNetwork{}, []string{"NETWORK", "4", `name=Libera;host=h;port=6667;tls=0;nickname=a;state=connected`})
	if !ok || n.TLS || n.Port != 6667 {
		t.Fatalf("first: %+v", n)
	}
	n, ok = ApplySojuNetwork(n, []string{"NETWORK", "4", `state=disconnected;error=timed\sout;nickname`})
	if !ok || n.Name != "Libera" || n.Host != "h" || n.TLS || n.Nickname != "" || n.Error != "timed out" || n.State != "disconnected" {
		t.Errorf("merged: %+v", n)
	}
	if other, _ := ApplySojuNetwork(n, []string{"NETWORK", "5", "state=connected"}); other.Host != "" || other.Name != "5" || !other.TLS {
		t.Errorf("another network inherited attributes: %+v", other)
	}
}

func TestZNCLogin(t *testing.T) {
	for _, c := range [][3]string{{"alex", "", "alex@irkki-control"}, {"alex@laptop", "", "alex@laptop-control"}, {"alex", "oftc", "alex/oftc"}} {
		if got := ZNCLogin(c[0], c[1]); got != c[2] {
			t.Errorf("ZNCLogin(%q, %q) = %q, want %q", c[0], c[1], got, c[2])
		}
	}
}
