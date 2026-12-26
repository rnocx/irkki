package relay

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestWeeChatNickDeltas(t *testing.T) {
	g := Group{Groups: []Group{{ID: 2}}}
	for _, tc := range []struct {
		event, data string
		want        int
	}{
		{"nicklist_nick_added", `{"parent_group_id":2,"id":3,"name":"alice","visible":true}`, 1},
		{"nicklist_nick_changed", `{"parent_group_id":2,"id":3,"name":"alice","visible":true,"prefix":"@"}`, 1},
		{"nicklist_nick_removing", `{"parent_group_id":2,"id":3}`, 0},
	} {
		if !g.ApplyNickEvent(Response{Event: tc.event, Body: json.RawMessage(tc.data)}) || len(g.Groups[0].Nicks) != tc.want {
			t.Fatal(g)
		}
	}
	if g.ApplyNickEvent(Response{Event: "nicklist_nick_added", Body: json.RawMessage(`{"parent_group_id":45,"id":1,"name":"no"}`)}) {
		t.Fatal("missing parent should fetch a snapshot")
	}
	if !g.ApplyNickEvent(Response{Event: "nicklist_group_removing", Body: json.RawMessage(`{"parent_group_id":0,"id":2}`)}) || len(g.Groups) != 0 {
		t.Fatal(g)
	}
}

type optionStub struct {
	Session
	value  bool
	writes []string
}

func (*optionStub) OptionsAvailable() bool { return true }
func (s *optionStub) Request(path string, _ any) (Response, error) {
	raw, _ := json.Marshal(Option{Name: strings.TrimPrefix(path, "GET /api/options/"), Value: s.value})
	return Response{Body: raw}, nil
}
func (s *optionStub) Input(id ID, text string) error {
	s.writes = append(s.writes, id.String()+text)
	s.value = text == "/set irc.look.smart_filter on"
	return nil
}
func TestWeeChatOptions(t *testing.T) {
	s := &optionStub{}
	o, err := FetchOption(s, "irc.look.smart_filter")
	if err != nil || o.Text() != "off" {
		t.Fatal(o, err)
	}
	if err = SetOption(s, 8, o, "on"); err != nil || len(s.writes) != 1 || s.writes[0] != "8/set irc.look.smart_filter on" {
		t.Fatal(s.writes, err)
	}
	if err = SetOption(s, 8, o, "off"); err == nil || len(s.writes) != 1 {
		t.Fatal("stale edit")
	}
	if _, err = FetchOption(s, "relay.network.password"); err == nil {
		t.Fatal("secret option allowed")
	}
	if _, err = FetchOption(&integrationStub{}, o.Name); err == nil {
		t.Fatal("unsupported API")
	}
	for _, value := range []string{"hi\n/quit", "x; /quit", "${sec.data.x}", "a\"b"} {
		if err = SetOption(s, 8, Option{Name: "weechat.look.highlight"}, value); err == nil || len(s.writes) != 1 {
			t.Fatal(value)
		}
	}
	if msg := OptionNotice(Response{Event: "option_changed", Type: "option", Body: json.RawMessage(`{"name":"relay.network.password","value":"bad"}`)}); msg != "" {
		t.Fatal(msg)
	}
}
func TestWeeChatServerScope(t *testing.T) {
	for _, name := range []string{"-all", "*", "a b", "a;/quit", "a\n/quit", ""} {
		if _, err := ServerCommand("disconnect", name); err == nil {
			t.Fatal(name)
		}
	}
	if cmd, err := ServerCommand("reconnect", "net-1"); err != nil || cmd != "/reconnect net-1" {
		t.Fatal(cmd, err)
	}
}

func TestWeeChatClockEvents(t *testing.T) {
	for raw, want := range map[string]string{"%H:%M": "15:04", "%T": "15:04:05", "${color:123}%T": ""} {
		body, _ := json.Marshal(Option{Name: clockOption, Value: raw})
		if got, ok := ClockUpdate(Response{Type: "option", Body: body, Event: "option_changed"}); !ok || got != want {
			t.Fatal(got, ok)
		}
	}
}

type controlStub struct {
	integrationStub
	commands []string
}

func (s *controlStub) Input(id ID, cmd string) error {
	s.commands = append(s.commands, id.String()+cmd)
	return nil
}

func TestWeeChatControlReadbacks(t *testing.T) {
	for _, tc := range []struct {
		cmd, body string
		verified  bool
	}{
		{"/buffer notify highlight", `{"id":7}`, false},
		{"/buffer notify highlight", `{"id":7,"notify":"highlight"}`, true},
		{"/buffer hide", `{"id":7,"hidden":true}`, true},
		{"/buffer set short_name Test", `{"id":7,"short_name":"Test"}`, true},
		{"/buffer move 5", `{"id":7,"number":5}`, true},
	} {
		s := &controlStub{}
		s.reply = Response{Type: "buffer", Body: json.RawMessage(tc.body)}
		verified, err := ExecuteAction(s, 7, tc.cmd)
		if err != nil || verified != tc.verified || len(s.commands) != 1 || s.path != "GET /api/buffers/7?lines=0&nicks=false" {
			t.Fatal(tc, verified, err, s.commands)
		}
	}
	b := Buffer{Modes: "+ntk private-key", Local: map[string]string{"type": "channel", "away": "private reason"}}
	if got := BufferSummary(b); strings.Contains(got, "private") || !strings.Contains(got, "+ntk") || !strings.Contains(got, "away") {
		t.Fatal(got)
	}
}
func TestWeeChatScriptControls(t *testing.T) {
	s := &controlStub{}
	s.reply = Response{Body: json.RawMessage(`[{"name":"foo.py","version":"1"}]`)}
	script := Script{Name: "foo.py", Version: "1"}
	for op, want := range map[string]string{"Reload": "/python reload foo", "Unload": "/python unload foo", "Options": "/fset plugins.var.python.foo.*"} {
		if err := script.Execute(s, 7, op); err != nil || s.commands[len(s.commands)-1] != "7"+want {
			t.Fatal(err, s.commands)
		}
	}
	script.Version = "2"
	if script.Execute(s, 7, "Unload") == nil || len(s.commands) != 3 {
		t.Fatal("unloaded a changed script")
	}
	for _, bad := range []string{"-all.py", "test.py\n/quit", "x.sh", "../x.py", "x;.py"} {
		if _, err := (Script{Name: bad}).ScriptCommand("Reload"); err == nil {
			t.Fatal(bad)
		}
	}
}
func TestWeeChatOptionGroups(t *testing.T) {
	seen := map[string]bool{}
	for _, name := range ManagedOptions {
		if seen[name] || strings.Contains(name, "password") {
			t.Fatal(name)
		}
		seen[name] = true
	}
	if len(seen) != 40 || len(OptionGroups) != 6 {
		t.Fatal(len(seen))
	}
}
