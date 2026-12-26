package relay

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestWeeChatWindowQueue(t *testing.T) {
	c := &Client{onDemand: true, info: serverInfo{API: 0x0600}}
	var buffers []Buffer
	for i := 1; i <= 600; i++ {
		buffers = append(buffers, Buffer{ID: ID(i)})
	}
	var w Windows
	w.Reset(c, buffers)
	var sent []request
	w.send = func(r request) { sent = append(sent, r) }
	for i := 1; i <= 5; i++ {
		w.Queue(ID(i), UnreadWindow)
	}
	w.Queue(6, HighlightWindow)
	if len(sent) != 3 {
		t.Fatal(sent)
	}
	w.Queue(600, SelectedWindow)
	w.Queue(600, SelectedWindow)
	if len(sent) != 4 || !strings.Contains(sent[3].Request, "/600?") {
		t.Fatal(sent)
	}
	w.Forget(600)
	if _, ok := w.Accept(Response{RequestID: sent[3].ID, Type: "buffer", Body: json.RawMessage(`{"id":600}`)}); ok {
		t.Fatal("closed buffer revived")
	}
	if h, ok := w.Accept(Response{RequestID: sent[0].ID, Type: "buffer", Body: json.RawMessage(`{"id":1}`)}); !h || !ok || w.Deferred(1) || len(sent) != 5 || !strings.Contains(sent[4].Request, "/6?") {
		t.Fatal(sent)
	}
	w.Accept(Response{RequestID: sent[1].ID, Code: 404})
	if !w.Deferred(2) || !w.failed[2] {
		t.Fatal("failed window became readable")
	}
	w.Retry(2)
	w.Queue(2, SelectedWindow)
	if !strings.Contains(sent[len(sent)-1].Request, "/2?") {
		t.Fatal(sent)
	}
	w.Reset(c, buffers)
	if _, ok := w.Accept(Response{RequestID: sent[2].ID, Type: "buffer", Body: json.RawMessage(`{"id":3}`)}); ok {
		t.Fatal("old session reply accepted")
	}
	c.onDemand = false
	w.Reset(c, buffers)
	if w.Queue(6, SelectedWindow) {
		t.Fatal("eager session queued")
	}
}

func TestWeeChatRemoteActions(t *testing.T) {
	ch := Buffer{Local: map[string]string{"type": "channel", "channel": "#test", "server": "example"}}
	args := map[string]string{"Server": "example", "Host/port": "irc.example.org/6697", "Modes (+imnpst or -imnpst)": "+it", "Number": "2", "Limit": "50", "Command": "/whois alice"}
	actions := RemoteActions(ch)
	if len(ActionGroups(actions)) != 6 {
		t.Fatal(actions)
	}
	for _, a := range actions {
		values := make([]string, len(a.Fields))
		for i, k := range a.Fields {
			values[i] = args[k]
			if values[i] == "" {
				values[i] = "sample"
			}
		}
		cmd, err := a.Command(values)
		if err != nil || !strings.HasPrefix(cmd, "/") || strings.Contains(cmd, "%!") {
			t.Fatal(a, cmd, err)
		}
		if a.Label == "Set topic" && cmd != "/topic #test sample" {
			t.Fatal(cmd)
		}
		if a.Label == "Set channel key" && (!a.Secret(0) || cmd != "/mode +k sample") {
			t.Fatal(cmd)
		}
		if a.Label == "Change server address" && cmd != "/set irc.server.example.addresses irc.example.org/6697" {
			t.Fatal(cmd)
		}
		for i, v := range values {
			for _, bad := range []string{"x\n/quit", "x;/quit", "\x00", "$" + "{sec.data.secret}"} {
				values[i] = bad
				if _, err := a.Command(values); err == nil {
					t.Fatal(a.Label, "accepted invalid input")
				}
			}
			values[i] = v
		}
	}
	for _, a := range RemoteActions(Buffer{}) {
		if a.Group == "Channel" {
			t.Fatal("channel action without a channel")
		}
	}
}

func TestWeeChatConfirmedRead(t *testing.T) {
	for body, want := range map[string]bool{
		`{"id":3,"last_read_line_id":5}`:                              true,
		`{"id":3,"last_read_line_id":4}`:                              false,
		`{"id":3,"last_read_line_id":-1}`:                             false,
		`{"id":3,"last_read_line_id":-1,"first_line_not_read":false}`: true,
		`{"id":3,"last_read_line_id":-1,"first_line_not_read":true}`:  false,
		`{"id":1,"last_read_line_id":7}`:                              false,
	} {
		if confirmedRead(Response{Type: "buffer", Body: json.RawMessage(body)}, 3, 5) != want {
			t.Fatal(body)
		}
	}
	c := &Client{}
	for range 65 {
		c.recordPing(time.Now())
	}
	m, ok := Statistics(c)
	if !ok || len(m.Samples) != 60 {
		t.Fatal(m)
	}
}
