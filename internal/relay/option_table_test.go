package relay

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestOptionTablePartialApply(t *testing.T) {
	s := new(optionStub)
	rows := OptionTable{
		{Option: Option{Name: "irc.look.smart_filter", Value: false, Default: false}, Draft: "on"},
		{Option: Option{Name: "irc.look.smart_filter_join", Value: false, Default: false}, Draft: "on"},
	}
	if !rows[0].Matches("IRC.*filter", true) || rows[0].Matches("highlight", false) {
		t.Fatal("wrong filtered rows")
	}
	// The stub exposes one shared value, so the second edit is stale after the first write.
	result, err := rows.Apply(s, 7)
	if err == nil || result.Pending() != 1 || result[0].Pending() || !result[1].Pending() || rows.Pending() != 2 {
		t.Fatalf("partial apply: %+v %v", result, err)
	}
	if _, err = result.Apply(s, 7); err == nil || len(s.writes) != 1 {
		t.Fatal("retry replayed a write")
	}
}
func TestOptionTableDefaultAndFilter(t *testing.T) {
	r := OptionRow{Option: Option{Name: "irc.look.smart_filter", Value: true, Default: false}, Draft: "on"}
	if !r.Modified() || !r.Matches("smart", true) || r.DefaultText() != "off" {
		t.Fatal(r)
	}
	r.Default = nil
	if r.Modified() || r.Matches("", true) || r.DefaultText() != "—" {
		t.Fatal("assumed an unknown default")
	}
}

type optionCatalog struct {
	Session
	native      bool
	askedSecret bool
}

func (s *optionCatalog) OptionsAvailable() bool { return s.native }
func (s *optionCatalog) Request(path string, body any) (Response, error) {
	var data any
	if path == "POST /api/completion" {
		line := body.(map[string]any)["command"].(string)
		if line == "/set " {
			names := []string{"env", "diff", "relay.network.password", "irc.server.example.autojoin"}
			for i := range 1125 {
				names = append(names, fmt.Sprintf("plugins.var.lua.test.%04d", i))
			}
			data = map[string]any{"list": names}
		} else {
			if strings.Contains(line, "password") {
				s.askedSecret = true
			}
			data = map[string]any{"list": []string{`"test value"`, `""`}}
		}
	} else {
		name := strings.TrimPrefix(path, "GET /api/options/")
		if strings.Contains(name, "password") {
			s.askedSecret = true
		}
		o := Option{Name: name, Type: "string", Value: "test value", Default: ""}
		if name == "irc.server.example.autojoin" {
			o.Value = nil
			o.Default = nil
		}
		data = o
	}
	raw, err := json.Marshal(data)
	return Response{Body: raw}, err
}

func TestOptionCatalog(t *testing.T) {
	for _, native := range []bool{false, true} {
		s := &optionCatalog{native: native}
		rows, note := LoadOptionTable(s, 7)
		if note != "" || len(rows) != 1127 || s.askedSecret {
			t.Fatalf("native=%v got %d options, %s", native, len(rows), note)
		}
		last := rows[1125]
		if last.Name != "plugins.var.lua.test.1124" || last.Draft != "test value" || last.ReadOnly {
			t.Fatal(last)
		}
		if native && (!rows[0].HasDefault() || rows[0].Draft != "null" || rows[0].Modified()) {
			t.Fatal(rows[0])
		}
		secret := rows[1126]
		if !secret.ReadOnly || secret.Draft != "••••" {
			t.Fatal("unmasked credential")
		}
		secret.Draft = "change"
		if _, err := (OptionTable{secret}).Apply(s, 7); err == nil {
			t.Fatal("accepted credential write")
		}
	}
}
