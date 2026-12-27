package injected

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
)

func TestInjectedListSnapshot(t *testing.T) {
	c := statusClient()
	b := c.open("net", "@status")
	for _, num := range []string{"321", "322", "323", "311"} {
		c.dispatch("raw", `{"serverId":"net","command":"`+num+`","params":["alice","#small","3","test topic"]}`)
	}
	lines := statusLines(c)
	if len(lines) != 4 {
		t.Fatal(lines)
	}
	c.dispatch("connection-state", `{"serverId":"net","nickname":"alice","status":"connected"}`)
	for len(c.events) > 0 {
		r := (<-c.events).Response
		if r.Type != "buffer" {
			continue
		}
		var snapshot relay.Buffer
		if err := json.Unmarshal(r.Body, &snapshot); err != nil {
			t.Fatal(err)
		}
		if len(snapshot.Lines) != 1 || !strings.HasPrefix(snapshot.Lines[0].Message, "311 ") {
			t.Fatalf("LIST replay: %+v", snapshot.Lines)
		}
	}
	if len(b.wire.Lines) != 1 {
		t.Fatal("LIST displaced server history")
	}
}

func TestInjectedStructuredWhois(t *testing.T) {
	c := statusClient()
	c.dispatch("whois", `{"serverId":"net","nick":"bob","ident":"user","hostname":"example.org","realname":"Example Bob","account":"bob","idle":0,"away":"out","channels":["@#one","#two"]}`)
	for len(c.events) > 0 {
		r := (<-c.events).Response
		if r.Type == "injected-whois" && r.BufferID != 0 {
			return
		}
	}
	t.Fatal("missing network-scoped WHOIS update")
}

func TestWhoisFieldsAndError(t *testing.T) {
	var v map[string]json.RawMessage
	if err := json.Unmarshal([]byte(`{"nick":"bob","ident":"user","hostname":"example.org","realname":"Example Bob","account":"bob","idle":0,"away":"out","channels":["@#one","#two"]}`), &v); err != nil {
		t.Fatal(err)
	}
	i := parseWhois(v).Info
	if i.RealName != "Example Bob" || i.Host != "example.org" || !i.IdleKnown || !i.Away || i.Channels != "@#one #two" || !i.AccountKnown {
		t.Fatal(i)
	}
	c := statusClient()
	c.dispatch("error", `{"serverId":"net","channel":"#private","error":"Cannot join","reason":"Invite only"}`)
	if len(c.buffers) != 1 {
		t.Fatal("opened failed join")
	}
	for len(c.events) > 0 {
		r := (<-c.events).Response
		if r.Type == "injected-error" {
			var problem CommandError
			if json.Unmarshal(r.Body, &problem) != nil || problem.Target != "#private" || !strings.Contains(problem.Message, "Invite only") {
				t.Fatal(problem)
			}
			return
		}
	}
	t.Fatal("no command error")
}

func TestInjectedModerationNumerics(t *testing.T) {
	for index, pair := range [][2]string{{"367", "368"}, {"348", "349"}, {"346", "347"}} {
		c := statusClient()
		b := c.open("net", "@status")
		l := core.NewMaskList("#go", index)
		r := irc.NewRoster()
		for _, cmd := range pair {
			c.dispatch("raw", `{"serverId":"net","command":"`+cmd+`","params":["alice","#go","*!*@bad","op","1700000000"]}`)
		}
		for len(c.events) > 0 {
			reply := (<-c.events).Response
			if reply.Type != "line" || reply.BufferID != b.wire.ID {
				continue
			}
			var line relay.Line
			if err := json.Unmarshal(reply.Body, &line); err != nil {
				t.Fatal(err)
			}
			l.Relay(r, line, true)
		}
		if l.Loading || len(l.Rows) != 1 || l.Rows[0].Mask != "*!*@bad" || l.Rows[0].Setter != "op" {
			t.Fatal(pair, l)
		}
	}
}
