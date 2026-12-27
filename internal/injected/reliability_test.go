package injected

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestInjectedSendWindow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &apiClient{paced: true}
		var sent []time.Time
		for i := 0; i < 95; i++ {
			if err := a.wait(t.Context(), true); err != nil {
				t.Fatal(err)
			}
			if i >= 30 && time.Since(sent[i-30]) < time.Minute {
				t.Fatalf("send %d exceeded rolling limit", i+1)
			}
			sent = append(sent, time.Now())
		}
		if isIRCSend("PUT", "/api/v1/networks/a/read-state") || !isIRCSend("PATCH", "/api/v1/networks/b") {
			t.Fatal("incorrect send classification")
		}
	})
}

func TestInjectedAllRawCommandsValidated(t *testing.T) {
	var requests []string
	c := closeClient(t, &requests)
	b := c.open("net", "#go")
	for _, cmd := range []string{"/whois " + strings.Repeat("x", 505), "/list " + strings.Repeat("é", 253), "/raw " + strings.Repeat("x", 511), string([]byte{0xff})} {
		if err := c.Input(b.wire.ID, cmd); err == nil {
			t.Errorf("accepted invalid %d-byte command", len(cmd))
		}
	}
	if len(requests) != 0 {
		t.Fatal(requests)
	}
	if err := c.Input(b.wire.ID, "\x0304,01██\x0f"); err != nil {
		t.Fatal(err)
	}
}

func TestInjectedBackfillKeepsNewestWindow(t *testing.T) {
	last := 1600
	c := mockAccountClient(func(r *http.Request) string {
		n := 500
		if last == 1600 {
			n = 100
		}
		var rows []string
		for i := last - n + 1; i <= last; i++ {
			rows = append(rows, fmt.Sprintf(`{"timestamp":%d,"type":"privmsg","nick":"bob","text":"line%d","id":%d}`, 1763200000000+i, i, i))
		}
		last -= n
		return fmt.Sprintf(`{"messages":[%s],"nextBefore":"cursor%d"}`, strings.Join(rows, ","), last)
	})
	b := c.open("net", "#go")
	if err := c.backfill(b.wire.ID, 1763200000001, false); err != nil {
		t.Fatal(err)
	}
	if len(b.wire.Lines) != 1000 {
		t.Fatal(len(b.wire.Lines))
	}
	for i, line := range b.wire.Lines {
		if line.Message != fmt.Sprintf("line%d", 601+i) {
			t.Fatalf("gap at %d: %s", i, line.Message)
		}
	}
}

func TestInjectedMessageIdentity(t *testing.T) {
	c := statusClient()
	b := c.open("net", "#go")
	var live map[string]json.RawMessage
	json.Unmarshal([]byte(`{"nick":"bob","timestamp":1234,"message":"art","tags":{"msgid":"a","account":"bob","self_msg":"yes","time":"bad\nvalue"}}`), &live)
	first, _ := c.line(b, live, false)
	for _, id := range []string{"123", "124", "124", "123"} {
		v := map[string]json.RawMessage{"nick": live["nick"], "timestamp": live["timestamp"], "text": live["message"], "id": json.RawMessage(id)}
		c.line(b, v, true)
	}
	if len(b.wire.Lines) != 2 || b.wire.Lines[0].ID != first.ID || first.ID == b.wire.Lines[1].ID {
		t.Fatal(b.wire.Lines)
	}
	live["tags"] = json.RawMessage(`{"msgid":"b"}`)
	if second, added := c.line(b, live, false); added || second.ID != b.wire.Lines[1].ID {
		t.Fatal("failed to pair second live message", second)
	}
	if !slices.Contains(first.Tags, "ircv3_account=bob") || slices.Contains(first.Tags, "self_msg") || slices.Contains(first.Tags, "ircv3_time=bad\nvalue") {
		t.Fatal(first.Tags)
	}
}

func TestInjectedReadRetryPreservesBoundary(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := statusClient()
		b := c.open("net", "#go")
		b.latest = 2000
		calls := 0
		c.api = &apiClient{base: "https://example.invalid", httpClient: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			var body struct{ LastReadTimestamp int64 }
			json.NewDecoder(r.Body).Decode(&body)
			if body.LastReadTimestamp != 2000 {
				t.Fatalf("advanced to %d", body.LastReadTimestamp)
			}
			status := 200
			if calls == 1 {
				status = 503
				b.latest = 3000
			}
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(`{"lastReadTimestamp":2000}`)), Header: make(http.Header)}, nil
		})}}
		if err := c.Read(b.wire.ID); err != nil || calls != 2 || c.lastseen["net:#go"] != 2000 {
			t.Fatal(err, calls, c.lastseen)
		}
	})
}

func TestInjectedStartupFields(t *testing.T) {
	n := Network{ID: "a", AutoJoinChannels: []string{"#a"}, PerformCommandCount: 2}
	n.SetStartup("#one, #two", "", false)
	if !slices.Equal(n.AutoJoinChannels, []string{"#one", "#two"}) || n.PerformCommands != nil {
		t.Fatal(n)
	}
	n.SetStartup("", "MODE me +i\n\nWHOIS me", false)
	if n.AutoJoinChannels == nil || len(n.AutoJoinChannels) != 0 || len(n.PerformCommands) != 2 {
		t.Fatal(n)
	}
	n.SetStartup("", "", true)
	if n.PerformCommands == nil || len(n.PerformCommands) != 0 {
		t.Fatal(n)
	}
}

func TestInjectedGeneralWindow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &apiClient{paced: true, haveWindow: true, remaining: 999, windowEnds: time.Now().Add(time.Hour)}
		start := time.Now()
		for range 121 {
			if err := a.wait(t.Context(), false); err != nil {
				t.Fatal(err)
			}
		}
		if time.Since(start) != time.Minute {
			t.Fatal("general request limit", time.Since(start))
		}
	})
}

func TestInjectedServerTimeFallback(t *testing.T) {
	v := map[string]json.RawMessage{"tags": json.RawMessage(`{"time":"2026-01-02T03:04:05.001Z"}`)}
	if timestamp(v).Format(time.RFC3339Nano) != "2026-01-02T03:04:05.001Z" {
		t.Fatal(timestamp(v))
	}
	v["timestamp"] = json.RawMessage("1234")
	if timestamp(v).UnixMilli() != 1234 {
		t.Fatal(timestamp(v))
	}
}

// Exercise history replay with repeated text, as in IRC art. Include the
// chronological merge and retention work, but keep HTTP and JSON decoding out.
func BenchmarkInjectedHistoryMerge(b *testing.B) {
	rows := make([]map[string]json.RawMessage, 1600)
	for i := range rows {
		rows[i] = map[string]json.RawMessage{"id": mustJSON(i + 1), "timestamp": mustJSON(1763200000000 + i), "nick": mustJSON("bob"), "type": mustJSON("privmsg"), "text": mustJSON("██")}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		c := statusClient()
		buf := c.open("net", "#go")
		for end := len(rows); end > 0; {
			start := max(0, end-500)
			for _, v := range rows[start:end] {
				c.line(buf, v, true)
			}
			c.sortLines(buf)
			end = start
		}
		if len(buf.wire.Lines) != historyLimit {
			b.Fatal(len(buf.wire.Lines))
		}
	}
}

func TestInjectedShortHistoryPages(t *testing.T) {
	for _, stuck := range []bool{false, true} {
		remaining := 8
		c := mockAccountClient(func(r *http.Request) string {
			remaining--
			cursor := fmt.Sprint(remaining)
			if stuck {
				cursor = "same"
			}
			return fmt.Sprintf(`{"messages":[{"timestamp":%d,"text":"page","id":%d}],"nextBefore":%q}`, 1000+remaining, remaining, cursor)
		})
		b := c.open("net", "#go")
		err := c.backfill(b.wire.ID, 1000, false)
		if stuck {
			if err == nil || len(b.wire.Lines) != 0 {
				t.Fatal("committed incomplete history", err)
			}
		} else if err != nil || len(b.wire.Lines) != 8 {
			t.Fatal("short pages were lost", err, len(b.wire.Lines))
		}
	}
}
