//go:build cgo && !ci

package gioui

import "testing"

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
