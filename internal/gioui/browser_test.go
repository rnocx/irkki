//go:build cgo && !ci

package gioui

import (
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/session"
)

func TestChannelBrowserGathersListAndJoins(t *testing.T) {
	a, n, srv := scriptApp(t, nil)
	a.mgr.Lock()
	a.submit("/list go")
	if !a.browser.open || a.browser.query.Text() != "go" {
		t.Fatalf("browser %+v", a.browser.open)
	}
	a.mgr.Unlock()
	waitFor(t, a, "LIST sent", func() bool { return srv.received("LIST") })
	srv.send(":irc.test 321 me Channel :Users Name")
	srv.send(":irc.test 322 me #golang 120 :Go programming")
	srv.send(":irc.test 322 me #gopher-tiny 3 :tiny")
	srv.send(":irc.test 322 me #rust 400 :Rust")
	srv.send(":irc.test 322 me #go-dev 45 :Go development")
	srv.send(":irc.test 323 me :End of /LIST")
	waitFor(t, a, "list done", func() bool { return n.List != nil && !n.List.Loading && len(n.List.Entries) == 4 })
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if rows := a.browserResults(); len(rows) != 3 {
		t.Fatalf("default filter hid small channels: %+v", rows)
	}
	a.browser.min.SetText("10")
	rows := a.browserResults()
	if len(rows) != 2 || rows[0].Name != "#golang" || rows[1].Name != "#go-dev" {
		t.Fatalf("results (query go, min 10, by members): %+v", rows)
	}
	a.browser.byName = true
	if rows := a.browserResults(); rows[0].Name != "#go-dev" {
		t.Errorf("by name: %+v", rows)
	}
	for _, e := range n.State.Buffer("Server").Entries {
		if len(e.Text) > 0 && (contains(e.Text, "#golang") || contains(e.Text, "Users Name")) {
			t.Errorf("list reply leaked into the Server buffer: %q", e.Text)
		}
	}
	a.joinListed("#golang")
	if a.browser.open {
		t.Error("browser still open")
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

type browserClient struct {
	demoOTRClient
	calls chan string
}

func (c browserClient) List() error            { c.calls <- "LIST"; return nil }
func (c browserClient) Join(name string) error { c.calls <- "JOIN " + name; return nil }

func TestChannelBrowserBackendSelection(t *testing.T) {
	for _, kind := range connKinds {
		t.Run(kind.tag, func(t *testing.T) {
			a := testApp(t)
			c := browserClient{calls: make(chan string, 4)}
			p := core.Profile{ID: "test", Name: "Test", Backend: kind.backend, Bouncer: kind.bouncer}
			a.mgr.Lock()
			parent := a.netOf(a.mgr.Add(p))
			parent.Client, parent.Ready = c, true
			n := parent
			if kind.backend != "" {
				p.ID = "child"
				n = a.netOf(a.mgr.Add(p))
				n.Parent, n.Client, n.Ready = parent.Network, c, true
			}
			a.selectBuffer(parent, "Server")
			a.submit("/list tiny")
			a.mgr.Unlock()
			expect := func(want string) {
				t.Helper()
				select {
				case got := <-c.calls:
					if got != want {
						t.Fatalf("got %s, want %s", got, want)
					}
				case <-time.After(time.Second):
					t.Fatalf("no %s", want)
				}
			}
			expect("LIST")
			a.mgr.Lock()
			defer a.mgr.Unlock()
			if a.browser.net != n || n.List == nil {
				t.Fatal("wrong network")
			}
			n.List.Entries["#small"] = session.ListedChannel{Name: "#small", Topic: "Tiny group", Users: 2}
			n.List.Entries["#other"] = session.ListedChannel{Name: "#other", Topic: "Other", Users: 20}
			n.List.Loading = false
			rows := a.browserResults()
			if len(rows) != 1 || rows[0].Name != "#small" {
				t.Fatalf("filtered results %+v", rows)
			}
			a.joinListed(rows[0].Name)
			expect("JOIN #small")
		})
	}
}
