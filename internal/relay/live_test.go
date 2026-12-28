package relay

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

// TestLiveRelay runs against real WeeChat servers. Set IRKKI_RELAY_LIVE to a
// comma separated list of host:port relays, each started with the password
// "testpass" and a buffer named "scratch" holding two lines.
func TestLiveRelay(t *testing.T) {
	list := os.Getenv("IRKKI_RELAY_LIVE")
	if list == "" {
		t.Skip("IRKKI_RELAY_LIVE not set")
	}
	for _, addr := range strings.Split(list, ",") {
		t.Run(addr, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			c, err := Connect(ctx, Config{OnDemand: true, URL: "ws://" + addr + "/api", Password: "testpass", AllowPlain: true})
			if err != nil {
				t.Fatal("connect:", err)
			}
			defer c.Close()
			events := make(chan Event, 4096) // One event per row when comparing native FSet.
			go c.Run(events)
			var version string
			var scratch *Buffer
			var windows Windows
			sawHotlist := false
			deadline := time.After(4 * time.Second)
		collect:
			for {
				select {
				case e, ok := <-events:
					if !ok {
						break collect
					}
					if e.Err != nil {
						t.Fatal("event error:", e.Err)
					}
					switch e.Response.Type {
					case "version":
						var v struct {
							API string `json:"relay_api_version"`
						}
						json.Unmarshal(e.Response.Body, &v)
						version = v.API
					case "buffers":
						var buffers []Buffer
						if err := json.Unmarshal(e.Response.Body, &buffers); err != nil {
							t.Fatal("buffers:", err)
						}
						windows.Reset(c, buffers)
						for i := range buffers {
							if strings.HasSuffix(buffers[i].Name, "scratch") {
								scratch = &buffers[i]
								if c.lazy() && !windows.Queue(scratch.ID, SelectedWindow) {
									t.Fatal("expected metadata only")
								}
							}
						}
					case "buffer":
						if handled, valid := windows.Accept(e.Response); handled {
							if !valid || scratch == nil || json.Unmarshal(e.Response.Body, scratch) != nil {
								t.Fatal("failed to hydrate scratch buffer")
							}
						}
					case "hotlist":
						sawHotlist = true
					}
					if scratch != nil && len(scratch.Lines) >= 2 && sawHotlist && version != "" {
						break collect
					}
				case <-deadline:
					break collect
				}
			}
			t.Logf("api %s typing=%v hotlist=%v", version, c.TypingAvailable(), sawHotlist)
			if version == "" {
				t.Error("no version event")
			}
			if scratch == nil {
				t.Fatal("scratch buffer missing from snapshot")
			}
			if len(scratch.Lines) < 2 {
				t.Errorf("snapshot lines = %d", len(scratch.Lines))
			}
			if !sawHotlist {
				t.Error("no hotlist")
			}
			if r, err := c.Fetch(scratch.ID, 50); err != nil {
				t.Error("fetch:", err)
			} else if r.Type != "buffer" {
				t.Errorf("fetch type %q", r.Type)
			}
			if c.serverInfo().API >= 0x0600 {
				for _, count := range []int{0, 50} {
					r, err := FetchPart(c, scratch.ID, count)
					if err != nil {
						t.Fatal(err)
					}
					merged, err := MergePart(r, *scratch)
					if err != nil || merged.ID != scratch.ID || count > 0 && len(merged.Lines) < 2 {
						t.Fatalf("partial fetch %d: type %q, err %v", count, r.Type, err)
					}
				}
				if _, err := LoadedScripts(c); err != nil {
					t.Error("scripts:", err)
				}
			}
			rows, note := LoadOptionTable(c, scratch.ID)
			t.Logf("loaded %d remote options %s", len(rows), note)
			if len(rows) == 0 {
				t.Error("empty option table")
			}
			if os.Getenv("IRKKI_OPTION_FIXTURE") == addr {
				checkOptionEdit(t, c, scratch.ID, rows)
				checkFSetNames(t, c, scratch.ID, rows)
			}
			if c.OptionsAvailable() {
				if _, err := FetchOption(c, clockOption); err != nil {
					t.Error("clock:", err)
				}
			}
			if err := c.Input(scratch.ID, "/print -buffer "+scratch.Name+" live line"); err != nil {
				t.Error("input:", err)
			}
			gotLine := false
			wait := time.After(3 * time.Second)
			for !gotLine {
				select {
				case e := <-events:
					if e.Response.Type == "line" && e.Response.BufferID == scratch.ID {
						gotLine = true
					}
				case <-wait:
					t.Error("live line never arrived")
					gotLine = true
				}
			}
			if c.serverInfo().API >= 0x0600 && scratch.Type == "formatted" {
				checkPeerRead(t, ctx, addr, c, scratch.ID)
			} else if err := c.Read(scratch.ID); err != nil {
				t.Error("read:", err)
			}
		})
	}
}

// TestLiveRelayOTR drives WeeChat's own OTR plugin through the relay. Set
// IRKKI_RELAY_OTR_LIVE to host:port=yes or host:port=no, comma separated: yes
// for a development-branch WeeChat with a private buffer "irc.t.bob" (and the
// plugin built), no for one without the plugin.
func TestLiveRelayOTR(t *testing.T) {
	list := os.Getenv("IRKKI_RELAY_OTR_LIVE")
	if list == "" {
		t.Skip("IRKKI_RELAY_OTR_LIVE not set")
	}
	for _, item := range strings.Split(list, ",") {
		addr, want, _ := strings.Cut(item, "=")
		t.Run(item, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			c, err := Connect(ctx, Config{URL: "ws://" + addr + "/api", Password: "testpass", AllowPlain: true})
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			have, version := c.NativeOTR()
			t.Logf("WeeChat %s native OTR=%v", version, have)
			if have != (want == "yes") {
				t.Fatalf("NativeOTR = %v, want %s", have, want)
			}
			if err := OTRCommandError(c, "/otr status"); (err == nil) != have {
				t.Fatalf("gate disagrees with NativeOTR: %v", err)
			}
			if !have {
				return
			}
			events := make(chan Event, 256)
			go c.Run(events)
			var pm Buffer
			for pm.ID == 0 {
				select {
				case e := <-events:
					if e.Response.Type == "buffers" {
						var buffers []Buffer
						json.Unmarshal(e.Response.Body, &buffers)
						for _, b := range buffers {
							if b.Name == "irc.t.bob" {
								pm = b
							}
						}
					}
				case <-time.After(10 * time.Second):
					t.Fatal("no private buffer")
				}
			}
			if err := c.Input(pm.ID, "/otr status"); err != nil {
				t.Fatal(err)
			}
			for deadline := time.After(10 * time.Second); ; {
				select {
				case e := <-events:
					if e.Response.Event != "buffer_line_added" || e.Response.BufferID != pm.ID {
						continue
					}
					var line Line
					json.Unmarshal(e.Response.Body, &line)
					if strings.Contains(line.Prefix, "otr") {
						t.Logf("plugin answered: %q", line.Message)
						return
					}
				case <-deadline:
					t.Fatal("WeeChat's OTR plugin did not answer /otr status")
				}
			}
		})
	}
}

// checkPeerRead exercises the API from a second connected client. Input
// replies acknowledge scheduling, so wait for the command to actually run.
func checkPeerRead(t *testing.T, ctx context.Context, addr string, writer *Client, id ID) {
	t.Helper()
	peer, err := Connect(ctx, Config{URL: "ws://" + addr + "/api", Password: "testpass", AllowPlain: true})
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	events := make(chan Event, 64)
	go peer.Run(events)
	go func() {
		for range events {
		}
	}()
	listed := func() bool {
		r, err := peer.Request("GET /api/hotlist", nil)
		if err != nil {
			t.Fatal(err)
		}
		var entries []struct {
			BufferID ID `json:"buffer_id"`
		}
		if err := json.Unmarshal(r.Body, &entries); err != nil {
			t.Fatal(err)
		}
		for _, item := range entries {
			if item.BufferID == id {
				return true
			}
		}
		return false
	}
	if err := writer.Input(id, "/hotlist add message"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for !listed() {
		if time.Now().After(deadline) {
			t.Fatal("scratch did not appear in the second client's hotlist")
		}
		time.Sleep(50 * time.Millisecond)
	}
	latest, err := peer.Fetch(id, 1)
	if err != nil {
		t.Fatal(err)
	}
	var fresh Buffer
	if err = json.Unmarshal(latest.Body, &fresh); err != nil || len(fresh.Lines) == 0 {
		t.Fatal("missing scratch history", err)
	}
	if err := ReadThrough(writer, id, time.Now(), "relay:"+fresh.Lines[len(fresh.Lines)-1].ID.String()); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		r, err := peer.Fetch(id, 1)
		if err != nil {
			t.Fatal(err)
		}
		var b Buffer
		if err := json.Unmarshal(r.Body, &b); err != nil {
			t.Fatal(err)
		}
		if len(b.Lines) > 0 && b.LastRead == b.Lines[len(b.Lines)-1].ID && !listed() {
			writer.Close()
			checkReconnect(t, ctx, addr, peer, b)
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("second client did not see both updated read marker and cleared hotlist")
}

// A second client writes while the original client is offline. The next
// session must load that line once, behind the previous read marker.
func checkReconnect(t *testing.T, ctx context.Context, addr string, peer *Client, previous Buffer) {
	t.Helper()
	const message = "irkki offline recovery probe"
	if err := peer.Input(previous.ID, "/print -buffer "+previous.Name+" "+message); err != nil {
		t.Fatal(err)
	}
	var probe ID
	deadline := time.Now().Add(3 * time.Second)
	for probe == 0 {
		r, err := peer.Fetch(previous.ID, 5)
		if err != nil {
			t.Fatal(err)
		}
		var b Buffer
		if err = json.Unmarshal(r.Body, &b); err != nil {
			t.Fatal(err)
		}
		for _, l := range b.Lines {
			if l.ID > previous.LastRead && strings.Contains(l.Message, message) {
				probe = l.ID
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("offline line never reached WeeChat")
		}
		if probe == 0 {
			time.Sleep(50 * time.Millisecond)
		}
	}
	c, err := Connect(ctx, Config{OnDemand: true, URL: "ws://" + addr + "/api", Password: "testpass", AllowPlain: true})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	events := make(chan Event, 64)
	go c.Run(events)
	var w Windows
	for e := range events {
		if e.Err != nil {
			t.Fatal(e.Err)
		}
		r := e.Response
		if r.RequestID == "snapshot" {
			var all []Buffer
			if json.Unmarshal(r.Body, &all) != nil {
				t.Fatal("bad reconnect snapshot")
			}
			w.Reset(c, all)
			if !w.Queue(previous.ID, SelectedWindow) {
				t.Fatal("missing buffer after reconnect")
			}
		}
		if handled, valid := w.Accept(r); handled {
			var b Buffer
			if !valid || json.Unmarshal(r.Body, &b) != nil || b.LastRead != previous.LastRead {
				t.Fatal("read marker changed during recovery")
			}
			count := 0
			for _, l := range b.Lines {
				if l.ID == probe {
					count++
				}
			}
			if count != 1 {
				t.Fatalf("offline probe appeared %d times", count)
			}
			return
		}
	}
	t.Fatal("session ended during reconnect")
}

// Only exercise writes on the disposable local server started by scripts/test-weechat.py.
func checkOptionEdit(t *testing.T, c *Client, id ID, rows OptionTable) {
	t.Helper()
	for _, r := range rows {
		if r.Name != "weechat.look.mouse" {
			continue
		}
		original := r.Text()
		r.Draft = "on"
		if original == "on" {
			r.Draft = "off"
		}
		changed, err := (OptionTable{r}).Apply(c, id)
		if err != nil || changed.Pending() != 0 {
			t.Fatalf("toggle mouse setting: %v", err)
		}
		changed[0].Draft = original
		restored, err := changed.Apply(c, id)
		if err != nil || restored.Pending() != 0 {
			t.Fatalf("restore mouse setting: %v", err)
		}
		return
	}
	t.Fatal("missing mouse setting")
}

func checkFSetNames(t *testing.T, c *Client, id ID, rows OptionTable) {
	t.Helper()
	if err := c.Input(id, "/fset *"); err != nil {
		t.Fatal(err)
	}
	var lines []Line
	for range 20 {
		r, err := c.Request("GET /api/buffers/fset.fset/lines?colors=strip", nil)
		if err == nil && json.Unmarshal(r.Body, &lines) == nil && len(lines) > 0 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	names := map[string]bool{}
	for _, row := range rows {
		names[row.Name] = true
	}
	var count int
	for _, l := range lines {
		fields := strings.Fields(l.Message)
		if len(fields) < 3 {
			continue
		}
		name := fields[0]
		if name == "--" || name == "*" {
			name = fields[1]
		}
		if !names[name] {
			t.Fatalf("native FSet option missing: %q", name)
		}
		count++
	}
	t.Logf("matched %d native FSet names", count)
	if count < 100 {
		t.Fatal("missing native FSet list")
	}
}
