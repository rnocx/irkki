package relay

import (
	"encoding/json"
	"slices"
	"testing"
	"unicode/utf8"
)

type integrationStub struct {
	Session
	path  string
	body  any
	reply Response
}

func (s *integrationStub) Request(path string, body any) (Response, error) {
	s.path, s.body = path, body
	return s.reply, nil
}

func TestWeeChatScopedCompletion(t *testing.T) {
	s := &integrationStub{}
	commands := []string{"/settings", "/save", "/join"}
	state, err := CompleteInput(s, 7, "/irkki se", 9, false, commands)
	if err != nil || state == nil {
		t.Fatal(err)
	}
	if got, _ := state.Apply(); got != "/irkki settings " {
		t.Fatal(got)
	}
	for _, cursor := range []int{2, 17} {
		CompleteInput(s, 7, "/irkki config abc", cursor, false, commands)
	}
	if s.path != "" {
		t.Fatal("local arguments sent to relay")
	}
	s.reply.Body = json.RawMessage(`{"position_replace":5,"add_space":true,"list":["weechat.look.buffer_time_format"]}`)
	state, err = CompleteInput(s, 7, "/wc set wee after", 11, true, commands)
	if err != nil || state == nil {
		t.Fatal(err)
	}
	body := s.body.(map[string]any)
	if body["command"] != "/set wee after" || body["position"] != 8 || body["buffer_id"] != ID(7) {
		t.Fatal(body)
	}
	if got, _ := state.Apply(); got != "/wc set weechat.look.buffer_time_format after" {
		t.Fatal(got)
	}
	s.reply.Body = json.RawMessage(`{"position_replace":1,"list":["save","set"]}`)
	state, _ = CompleteInput(s, 7, "/s", 2, false, commands)
	if state == nil || !slices.Equal(state.Matches, []string{"save", "set", "settings"}) {
		t.Fatal(state)
	}
	s.reply.Body = json.RawMessage(`{"position_replace":6,"list":["alice"]}`)
	text := "hejå al"
	state, err = Complete(s, 7, text, utf8.RuneCountInString(text))
	if err != nil || state == nil {
		t.Fatal(err)
	}
	if got, _ := state.Apply(); got != "hejå alice" {
		t.Fatal(got)
	}
}

func TestWeeChatScriptsAndStatus(t *testing.T) {
	s := &integrationStub{reply: Response{Body: json.RawMessage(`[{"name":"z.pl"},{"name":"A.py","version":"2","author":"Ada","description":"hi\nthere","license":"MIT"}]`)}}
	rows, err := LoadedScripts(s)
	if err != nil || s.path != "GET /api/scripts" || len(rows) != 2 || rows[0].Name != "A.py" || rows[0].Description != "hi there" {
		t.Fatal(rows, err)
	}
	for _, bad := range []string{"null", "{}", `[{"name":""}]`} {
		s.reply.Body = json.RawMessage(bad)
		if _, err := LoadedScripts(s); err == nil {
			t.Fatal(bad)
		}
	}
	c := &Client{info: serverInfo{Version: "4.10.6", API: 0x0600}}
	if got := Describe(c); got != "WeeChat 4.10.6 · API 0.6.0" {
		t.Fatal(got)
	}
}

func TestWeeChatPartialFetch(t *testing.T) {
	s := &integrationStub{reply: Response{Type: "lines", Body: json.RawMessage(`[{"id":2,"message":"old"}]`)}}
	b := Buffer{ID: 5, Name: "#go", Title: "current", LastRead: 4}
	r, err := fetchPart(s, 5, 1200)
	if err != nil || s.path != "GET /api/buffers/5/lines?lines=-1000&colors=ansi" {
		t.Fatal(s.path, err)
	}
	part, err := MergePart(r, b)
	if err != nil || len(part.Lines) != 1 || part.Title != "current" || part.LastRead != 4 {
		t.Fatal(part, err)
	}
	if _, err = MergePart(r, Buffer{ID: 6}); err == nil {
		t.Fatal("stale response accepted")
	}
	s.reply = Response{Type: "nick_group", Body: json.RawMessage(`{"id":9,"nicks":[{"name":"alice"}]}`)}
	r, err = fetchPart(s, 5, 0)
	if err != nil || s.path != "GET /api/buffers/5/nicks?colors=ansi" {
		t.Fatal(s.path, err)
	}
	part, err = MergePart(r, part)
	if err != nil || part.Lines != nil || len(part.Root.Nicks) != 1 || part.Root.Nicks[0].Name != "alice" {
		t.Fatal(part, err)
	}
}

func TestWeeChatHotlistPriority(t *testing.T) {
	if u, h := HotlistCounts([]int{5, 0, 0, 0}, true); u != 0 || h != 0 {
		t.Fatal(u, h)
	}
	if u, h := HotlistCounts([]int{5, 2, 1, 1}, true); u != 4 || h != 1 {
		t.Fatal(u, h)
	}
	if u, h := HotlistCounts([]int{5, 2, 1, 1}, false); u != 9 || h != 1 {
		t.Fatal(u, h)
	}
}
