//go:build !noweb

package relayapi

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/webbridge"
)

type reporterFixture struct{ *controlFixture }

func (reporterFixture) HostList(context.Context) ([]string, error) {
	return []string{"Listener    127.0.0.1:9000"}, nil
}

func TestHostReportPermissions(t *testing.T) {
	for name, tc := range map[string]struct {
		access  Access
		queries bool
		want    int
	}{
		"commands":       {Access{Commands: true}, false, 200},
		"everything":     {Access{Commands: true, Moderate: true}, true, 200},
		"one network":    {Access{Commands: true, Networks: []string{"n"}}, false, 200},
		"chat only":      {Access{}, false, 403},
		"read only":      {Access{ReadOnly: true}, false, 403},
		"moderate only":  {Access{Moderate: true}, false, 403},
		"queries only":   {Access{}, true, 403},
		"channel filter": {Access{Commands: true, Channels: []string{"#go"}}, false, 403},
		"server filter":  {Access{Commands: true, Servers: []string{"s"}}, false, 403},
	} {
		t.Run(name, func(t *testing.T) {
			f := reporterFixture{&controlFixture{Feed: webbridge.NewFeed()}}
			t.Cleanup(func() { f.Close() })
			cfg := config()
			cfg.Access, cfg.Queries = tc.access, tc.queries
			s, err := Start(cfg, f)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(s.Stop)
			c, err := Connect(t.Context(), relay.Config{URL: s.URL, Password: password})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { c.Close() })
			if c.Supports(hostVersion) != (tc.want == 200) {
				t.Fatal("capabilities", c.Capabilities())
			}
			call := func(path, token, body string) int {
				req := httptest.NewRequest("GET", path, strings.NewReader(body))
				if token != "" {
					req.Header.Set("Authorization", "Bearer "+token)
				}
				w := httptest.NewRecorder()
				s.ServeHTTP(w, req)
				return w.Code
			}
			for _, report := range HostReports {
				path := prefix + "host/" + report
				if got := call(path, c.token, ""); got != tc.want {
					t.Fatal(report, got)
				}
				if got := call(path, "", ""); got != 401 {
					t.Fatal("unauthenticated", got)
				}
				if tc.want == 200 {
					if got := call(path, c.token, "x"); got != 400 {
						t.Fatal("took a body", got)
					}
					if got := call(path+"?a=1", c.token, ""); got == 200 {
						t.Fatal("took a query", got)
					}
					reply, err := c.Host(report)
					if err != nil || reply.Title == "" || len(reply.Rows) == 0 {
						t.Fatal(report, reply, err)
					}
				}
			}
		})
	}
}

// Older guests read at most 1024 bytes of the login reply.
func TestLoginReplyFits(t *testing.T) {
	cfg := config()
	cfg.Access, cfg.Queries, cfg.SyncReads = Access{Commands: true, Moderate: true, OTR: true}, true, true
	f := &controlFixture{Feed: webbridge.NewFeed()}
	t.Cleanup(func() { f.Close() })
	s, err := Start(cfg, f)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Stop)
	caps := s.capabilities()
	if !slices.Contains(caps, "otr") {
		caps = append(caps, "otr")
	}
	data, err := json.Marshal(login{Token: strings.Repeat("t", 64), Capabilities: caps})
	if err != nil || len(data) > 1024 {
		t.Fatal(len(data), err)
	}
}

func TestHostWindowVisibility(t *testing.T) {
	row := webbridge.Buffer{Status: true, Host: true}
	for name, tc := range map[string]struct {
		access Access
		want   bool
	}{
		"commands":       {Access{Commands: true}, true},
		"no server rows": {Access{Commands: true, NoStatus: true}, true},
		"network filter": {Access{Commands: true, Networks: []string{"n"}}, false},
		"channel filter": {Access{Commands: true, Channels: []string{"#go"}}, false},
		"server filter":  {Access{Commands: true, Servers: []string{"s"}}, false},
		"chat only":      {Access{}, false},
		"read only":      {Access{ReadOnly: true}, false},
	} {
		s := &Server{access: tc.access}
		if got := s.visible(webbridge.Network{}, row); got != tc.want {
			t.Error(name, got)
		}
	}
}

func TestHostWindowNeedsAsking(t *testing.T) {
	snap := webbridge.Snapshot{Networks: []webbridge.Network{{ID: 1}, {ID: 2, Buffers: []webbridge.Buffer{{Status: true, Host: true}}}}}
	if got := forGuest(snap, false); len(got.Networks) != 1 || got.Networks[0].ID != 1 {
		t.Error("an older guest got the window", got.Networks)
	}
	if got := forGuest(snap, true); len(got.Networks) != 2 || len(snap.Networks) != 2 {
		t.Error("window lost", got.Networks, snap.Networks)
	}
}

type fakeControl struct {
	webbridge.Session
	changed []string
}

func (f *fakeControl) HostNetworks(context.Context) ([]webbridge.HostNetwork, error) {
	return []webbridge.HostNetwork{{ProfileID: "p-one", Name: "One"}, {ProfileID: "p-two", Name: "Two"}}, nil
}
func (f *fakeControl) HostChange(_ context.Context, verb, id, _ string) (string, error) {
	f.changed = append(f.changed, verb+" "+id)
	return "", nil
}

func TestHostNetworksKeepToTheFilter(t *testing.T) {
	control := &fakeControl{}
	s := &Server{source: control, salt: []byte("salt"), access: Access{Commands: true, Networks: []string{"p-one"}}}
	list, profiles, err := s.hostNetworks(t.Context(), control)
	if err != nil || len(list.Networks) != 1 || list.Networks[0].Name != "One" || strings.Contains(list.Networks[0].ID, "p-one") || profiles[list.Networks[0].ID] != "p-one" {
		t.Fatal(list, profiles, err)
	}
	post := func(s *Server, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		s.networks(t.Context(), w, httptest.NewRequest("POST", prefix+"host/disconnect", strings.NewReader(body)), "disconnect")
		return w
	}
	other := &Server{source: control, salt: []byte("salt"), access: Access{Commands: true}}
	_, all, _ := other.hostNetworks(t.Context(), control)
	for id, profile := range all {
		if profile == "p-two" {
			if w := post(s, `{"id":"`+id+`"}`); !strings.Contains(w.Body.String(), "unknown-network") || len(control.changed) != 0 {
				t.Error("changed a filtered network", w.Body, control.changed)
			}
		}
	}
	join := func(body string) int {
		w := httptest.NewRecorder()
		s.networks(t.Context(), w, httptest.NewRequest("POST", prefix+"host/join", strings.NewReader(body)), "join")
		return w.Code
	}
	for body, want := range map[string]int{`{"id":"x","channel":"#go"}`: 200, `{"id":"x"}`: 400, `{"id":"x","channel":"#a b"}`: 400, `{"id":"x","channel":"nick"}`: 400} {
		if got := join(body); got != want {
			t.Error(body, got)
		}
	}
	if w := post(s, `{"id":"x","channel":"#go"}`); w.Code != 400 {
		t.Error("disconnect took a channel", w.Code)
	}
	for _, body := range []string{"", `{}`, `{"id":"x","more":1}`, `{"id":"x"} {}`, `{"id":"` + strings.Repeat("x", 600) + `"}`} {
		if w := post(s, body); w.Code != 400 {
			t.Error(body, w.Code)
		}
	}
	for _, access := range []Access{{}, {ReadOnly: true, Commands: true}, {Commands: true, Channels: []string{"#go"}}, {Commands: true, Servers: []string{"x"}}} {
		if w := post(&Server{source: control, access: access}, `{"id":"x"}`); w.Code != 403 {
			t.Error(access, w.Code)
		}
	}
}

// A listener that may not change networks, or is limited to some, takes no
// server changes, and a password is refused over an unencrypted connection.
type serverSource struct{ fakeControl }

func (f *serverSource) HostServer(context.Context, webbridge.ServerChange) (string, error) {
	f.changed = append(f.changed, "server")
	return "", nil
}

func TestServerChangesAreGated(t *testing.T) {
	for _, tc := range []struct {
		access     Access
		verb, body string
		remote     string
		want       int
	}{
		{Access{}, "add", `{}`, "127.0.0.1:1", 403},
		{Access{Commands: true, ReadOnly: true}, "add", `{}`, "127.0.0.1:1", 403},
		{Access{Commands: true, Channels: []string{"#a"}}, "edit", `{}`, "127.0.0.1:1", 403},
		{Access{Commands: true, Networks: []string{"a"}}, "add", `{}`, "127.0.0.1:1", 403},
		{Access{Commands: true}, "add", `{"name":"n","password":"p"}`, "203.0.113.5:1", 400},
		{Access{Commands: true}, "add", `{"id":"x"}`, "127.0.0.1:1", 400},
		{Access{Commands: true}, "remove", `{}`, "127.0.0.1:1", 400},
		{Access{Commands: true}, "add", `{"tls":false}`, "127.0.0.1:1", 400},
	} {
		s := &Server{access: tc.access, source: &serverSource{}}
		r := httptest.NewRequest("POST", prefix+"host/server-"+tc.verb, strings.NewReader(tc.body))
		r.RemoteAddr = tc.remote
		w := httptest.NewRecorder()
		s.servers(t.Context(), w, r, tc.verb)
		if w.Code != tc.want {
			t.Error(tc.access, tc.verb, tc.body, w.Code)
		}
	}
}

// A host that only knows plain IRC is never asked for another type.
func TestServerTypeNeedsANewerHost(t *testing.T) {
	c := &Client{base: "https://host.example/", capabilities: []string{serversVersion}}
	if _, err := c.ChangeServer("add", HostServer{Type: "soju"}); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Fatal(err)
	}
}
