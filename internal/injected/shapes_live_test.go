package injected

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/relay"
)

// TestLiveAPIShapes signs in to the real service and logs the JSON shape of
// what it sends: field names and types, never values. It only reads.
//
//	IRKKI_INJECTED_TOKEN=inj_pat_... go test -count=1 -v -run LiveAPI ./internal/injected
//
// IRKKI_INJECTED_ADDRESS overrides the server, and IRKKI_INJECTED_WATCH how
// long to watch the event stream (default 30s).
func TestLiveAPIShapes(t *testing.T) {
	token := os.Getenv("IRKKI_INJECTED_TOKEN")
	if token == "" {
		t.Skip("set IRKKI_INJECTED_TOKEN to test against the real service")
	}
	address := os.Getenv("IRKKI_INJECTED_ADDRESS")
	if address == "" {
		address = "injected-irc.com:443"
	}
	watch, err := time.ParseDuration(os.Getenv("IRKKI_INJECTED_WATCH"))
	if err != nil {
		watch = 30 * time.Second
	}
	// Keep the real OTR keys out of it, on macOS (HOME) and Linux alike.
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	ctx, cancel := context.WithTimeout(context.Background(), watch+3*time.Minute)
	defer cancel()
	c, err := ConnectAPI(ctx, relay.Config{URL: address, Password: token})
	if err != nil {
		t.Fatal("sign-in: ", err)
	}
	defer c.Close()
	get := func(path string) map[string]json.RawMessage {
		var result map[string]json.RawMessage
		endpoint, _, _ := strings.Cut(path, "?")
		if err := c.api.request(ctx, http.MethodGet, path, nil, &result); err != nil {
			t.Errorf("GET %s: %v", endpoint, err)
			return nil
		}
		data, _ := json.Marshal(result)
		t.Logf("GET %s: %s", endpoint, shape(data))
		return result
	}
	get("/api/v1/me")
	get("/api/v1/networks")
	for server := range c.servers {
		base := "/api/v1/networks/" + url.PathEscape(server)
		channels, _ := namedList(get(base + "/channels")["channels"])
		if len(channels) > 0 {
			get(base + "/members?channel=" + url.QueryEscape(channels[0].name))
			get(base + "/messages?limit=3&target=" + url.QueryEscape(channels[0].name))
		}
		get(base + "/buffers")
		get(base + "/read-state")
		break
	}

	stream, stop := context.WithTimeout(ctx, watch)
	defer stop()
	req, _ := http.NewRequestWithContext(stream, http.MethodGet, c.api.base+"/api/v1/events?events="+url.QueryEscape(strings.Join(apiEvents, ",")), nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "text/event-stream")
	response, err := c.openEventStream(req)
	if err != nil {
		t.Fatal("event stream: ", withoutURL(err))
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatal("event stream: ", responseError(response))
	}
	t.Logf("Stream open (%s). Watching for event types without sending commands.", response.Proto)
	watched := []string{"ban-list", "except-list", "invite-list", "list", "motd", "whois", "raw", "message"}
	observed := map[string]bool{}
	defer func() {
		for _, event := range watched {
			t.Logf("%s observed=%t", event, observed[event])
		}
	}()
	seen := map[string]bool{}
	name := ""
	scanner := bufio.NewScanner(response.Body)
	scanner.Buffer(nil, maxEventBytes)
	for scanner.Scan() {
		line := scanner.Text()
		if rest, ok := strings.CutPrefix(line, "event:"); ok {
			name = strings.TrimSpace(rest)
		}
		if rest, ok := strings.CutPrefix(line, "data:"); ok {
			if !slices.Contains(apiEvents, name) {
				continue
			}
			observed[name] = true
			if entry := name + " " + shape([]byte(rest)); !seen[entry] {
				seen[entry] = true
				t.Logf("event %s (%d bytes)", entry, len(rest))
			}
		}
	}
	if err := scanner.Err(); err != nil && stream.Err() == nil && err != io.EOF {
		t.Error("event stream: ", withoutURL(err))
	}
}

// shape describes JSON by its field names and types. Keys that look like
// channel names are hidden, as they are user data.
func shape(data []byte) string {
	var value any
	if json.Unmarshal(data, &value) != nil {
		return "not JSON"
	}
	var describe func(any) string
	describe = func(value any) string {
		switch v := value.(type) {
		case map[string]any:
			var fields []string
			for key, item := range v {
				if strings.ContainsAny(key, "#&!+") {
					key = "<channel>"
				}
				fields = append(fields, key+":"+describe(item))
			}
			slices.Sort(fields)
			return "{" + strings.Join(slices.Compact(fields), " ") + "}"
		case []any:
			if len(v) == 0 {
				return "[]"
			}
			return "[" + describe(v[0]) + "]"
		case string:
			if _, err := time.Parse(time.RFC3339Nano, v); err == nil {
				return "iso-time"
			}
			return "string"
		case float64:
			return "number"
		case bool:
			return "bool"
		}
		return "null"
	}
	return describe(value)
}
