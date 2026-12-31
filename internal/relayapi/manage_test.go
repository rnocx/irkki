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
