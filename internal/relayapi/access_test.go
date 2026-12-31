//go:build !noweb

package relayapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/webbridge"
)

type accessFixture struct {
	*controlFixture
	sent []webbridge.Send
}

func (f *accessFixture) Send(_ context.Context, m webbridge.Send) error {
	f.sent = append(f.sent, m)
	return nil
}

func TestRelayAccess(t *testing.T) {
	for _, tc := range []struct {
		name     string
		readOnly bool
	}{{"restricted", false}, {"read-only", true}} {
		t.Run(tc.name, func(t *testing.T) {
			f := &accessFixture{controlFixture: &controlFixture{Feed: webbridge.NewFeed()}}
			defer f.Close()
			channel := func(id uint64, server, label string) webbridge.Buffer {
				return webbridge.Buffer{ID: id, Name: "irc." + server + "." + label, Label: label, Target: id + 10, ReadTarget: id + 20, Server: server, Lines: []webbridge.Line{{Cursor: 41, Text: "retained"}, {Cursor: 42, Text: "latest"}}}
			}
			f.Publish([]webbridge.Network{
				{ID: 1, ProfileID: "home", Name: "same", Buffers: []webbridge.Buffer{channel(2, "net", "#go"), channel(3, "net", "#other"), channel(4, "else", "#go")}},
				{ID: 5, ProfileID: "away", Name: "same", Buffers: []webbridge.Buffer{channel(6, "net", "#go")}},
			})
			cfg := config()
			cfg.Access = Access{ReadOnly: tc.readOnly, Commands: !tc.readOnly, Networks: []string{"home"}, Servers: []string{"net"}, Channels: []string{"#go", "#new"}}
			s, err := Start(cfg, f)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Stop()
			c, err := Connect(t.Context(), relay.Config{URL: s.URL, Password: password})
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			if c.Supports("read-only") != tc.readOnly || c.Supports("join") == tc.readOnly || c.Supports("nick") || c.Supports("whois") || c.Supports("kick") {
				t.Fatal(c.Capabilities())
			}
			request := func(endpoint, body string, want int) string {
				t.Helper()
				method := "POST"
				if endpoint == "state" {
					method = "GET"
				}
				req := httptest.NewRequest(method, prefix+endpoint, strings.NewReader(body))
				req.Header.Set("Authorization", "Bearer "+c.token)
				w := httptest.NewRecorder()
				s.ServeHTTP(w, req)
				if w.Code != want {
					t.Fatalf("%s %s got %d want %d", endpoint, body, w.Code, want)
				}
				return w.Body.String()
			}
			var state State
			if json.Unmarshal([]byte(request("state", "", 200)), &state) != nil || len(state.Buffers) != 1 || state.Buffers[0].ID != 2 || (state.Buffers[0].Target == 0) != tc.readOnly || state.Buffers[0].ReadTarget != 0 {
				t.Fatalf("bad projection %+v", state)
			}
			history := func(net, id, target uint64, want int) {
				request("history", fmt.Sprintf(`{"epoch":%q,"network":%d,"buffer":%d,"target":%d,"before":42,"limit":1}`, state.Epoch, net, id, target), want)
			}
			history(1, 2, state.Buffers[0].Target, 200)
			for _, id := range []uint64{3, 4, 6} {
				net := uint64(1)
				if id == 6 {
					net = 5
				}
				history(net, id, id+10, 409)
				history(net, id, 0, 409)
				status := 409
				if tc.readOnly {
					status = 403
				}
				request("send", fmt.Sprintf(`{"network":%d,"buffer":%d,"target":%d,"text":"blocked"}`, net, id, id+10), status)
				request("part", fmt.Sprintf(`{"network":%d,"buffer":%d,"target":%d}`, net, id, id+10), status)
			}
			request("join", `{"network":1,"buffer":2,"target":12,"name":"#other"}`, 403)
			request("kick", `{"network":1,"buffer":2,"target":12,"name":"ann"}`, 403)
			request("nick", `{"network":1,"buffer":2,"target":12,"name":"ann"}`, 403)
			if tc.readOnly {
				request("send", `{"network":1,"buffer":2,"target":12,"text":"blocked"}`, 403)
				request("read", `{"network":1,"buffer":2,"target":22}`, 403)
			} else {
				request("topic", `{"network":1,"buffer":2,"target":12,"name":"#other new topic"}`, 400)
				request("topic", `{"network":1,"buffer":2,"target":12,"name":"-delete #other"}`, 400)
				request("join", `{"network":1,"buffer":2,"target":12,"name":"#go,#other"}`, 400)
			}
			if len(f.actions) != 0 || len(f.sent) != 0 {
				t.Fatal("request reached upstream")
			}
			if !tc.readOnly {
				request("join", `{"network":1,"buffer":2,"target":12,"name":"#new"}`, 204)
				if len(f.actions) != 1 || f.actions[0].Name != "#new" {
					t.Fatal(f.actions)
				}
			}
		})
	}
}

func TestRelayLegacyCommandSafety(t *testing.T) {
	c := &Client{targets: map[relay.ID]Message{4: {Network: 1, Buffer: 2, Target: 4}}}
	for _, input := range []string{"/msg ann private", "/me hello", "/topic hello", "/join #go", "/raw hello", "/part"} {
		t.Run(input, func(t *testing.T) {
			if c.Input(4, input) == nil {
				t.Fatal("legacy host accepted new operation")
			}
		})
	}
}

func TestRelayCommandPermissions(t *testing.T) {
	extended := []string{
		`join "name":"#go","args":"key"`, `part "name":"#go"`, `away "args":"lunch"`, `invite "name":"bob"`,
		`mode "args":"+m"`, `notice "name":"ann","args":"hi"`, `ban "name":"*!*@host"`, `unban "name":"*!*@host"`,
		`ctcp "name":"ann","args":"VERSION"`, `kick "name":"ann","args":"bye"`, `close "args":""`,
	}
	allowed := func(access Access, queries bool, channel bool) map[string]int {
		f := &controlFixture{Feed: webbridge.NewFeed()}
		t.Cleanup(func() { f.Close() })
		f.Publish([]webbridge.Network{{ID: 1, Buffers: []webbridge.Buffer{{ID: 2, Target: 4, Name: "#go", Members: []webbridge.Member{{Nick: "ann"}}}}}})
		cfg := config()
		cfg.Access, cfg.Queries = access, queries
		if channel {
			cfg.Channels = []string{"#go"}
		}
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
		codes := map[string]int{}
		request := func(label, kind, fields string) {
			req := httptest.NewRequest("POST", prefix+kind, strings.NewReader(`{"network":1,"buffer":2,"target":4,`+fields+`}`))
			req.Header.Set("Authorization", "Bearer "+c.token)
			w := httptest.NewRecorder()
			s.ServeHTTP(w, req)
			codes[label] = w.Code
		}
		for _, command := range extended {
			kind, fields, _ := strings.Cut(command, " ")
			request(kind, kind, fields)
		}
		if channel {
			request("join other", "join", `"name":"#other","args":"key"`)
			request("part other", "part", `"name":"#other"`)
			request("invite other", "invite", `"name":"bob","args":"#other"`)
			request("mode other", "mode", `"name":"#other","args":"+m"`)
			request("mode self", "mode", `"name":"me","args":"+i"`)
			request("notice other", "notice", `"name":"#other","args":"hi"`)
			request("ctcp stranger", "ctcp", `"name":"eve","args":"PING"`)
		}
		return codes
	}
	for label, code := range allowed(Access{}, false, false) {
		if code != 403 {
			t.Error("default listener", label, code)
		}
	}
	for label, code := range allowed(Access{ReadOnly: true}, false, false) {
		if code != 403 {
			t.Error("read-only listener", label, code)
		}
	}
	for label, code := range allowed(Access{Commands: true, Moderate: true}, true, false) {
		if code != 204 {
			t.Error("full listener", label, code)
		}
	}
	codes := allowed(Access{Commands: true, Moderate: true}, true, true)
	for label, code := range codes {
		want := 204
		if strings.Contains(label, " ") || label == "away" {
			want = 403
		}
		if code != want {
			t.Error("channel filter", label, code)
		}
	}
}

func TestRelayCommandsFromPrivateBuffer(t *testing.T) {
	f := &controlFixture{Feed: webbridge.NewFeed()}
	defer f.Close()
	f.Publish([]webbridge.Network{{ID: 1, Buffers: []webbridge.Buffer{{ID: 2, Target: 4, Name: "ann", Private: true}}}})
	cfg := config()
	cfg.Access, cfg.Queries = Access{Commands: true, Moderate: true}, true
	s, err := Start(cfg, f)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	c, err := Connect(t.Context(), relay.Config{URL: s.URL, Password: password})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for body, want := range map[string]int{
		`join "name":"#go"`: 204, `away "args":"lunch"`: 204, `mode "name":"#go","args":"+m"`: 204,
		`kick "name":"ann"`: 409, `part "name":"#go"`: 409, `mode "args":"+m"`: 409, `invite "name":"bob"`: 409,
	} {
		kind, fields, _ := strings.Cut(body, " ")
		req := httptest.NewRequest("POST", prefix+kind, strings.NewReader(`{"network":1,"buffer":2,"target":4,`+fields+`}`))
		req.Header.Set("Authorization", "Bearer "+c.token)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if w.Code != want {
			t.Error(body, w.Code)
		}
	}
}

func TestParseOperation(t *testing.T) {
	for input, want := range map[string]operation{
		"join #go key":      {Name: "#go", Args: "key"},
		"part":              {},
		"part see you":      {Args: "see you"},
		"part #go see you":  {Name: "#go", Args: "see you"},
		"mode +o ann":       {Args: "+o ann"},
		"mode #go +o ann":   {Name: "#go", Args: "+o ann"},
		"ctcp ann ping":     {Name: "ann", Args: "PING"},
		"kick ann too loud": {Name: "ann", Args: "too loud"},
		"away":              {},
		"otr":               {Name: "status"},
		"otr verify AB CD":  {Name: "verify", Args: "AB CD"},
	} {
		command, args, _ := strings.Cut(input, " ")
		if got, err := parseOperation(command, args); err != nil || got != want {
			t.Error(input, got, err)
		}
	}
	for _, input := range []string{"join", "ban", "ban a b", "notice ann", "nick a b", "topic", "otr trust", "otr stop", "otr off"} {
		command, args, _ := strings.Cut(input, " ")
		if _, err := parseOperation(command, args); err == nil {
			t.Error("accepted", input)
		}
	}
}
