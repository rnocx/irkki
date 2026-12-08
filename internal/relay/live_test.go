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
			c, err := Connect(ctx, Config{URL: "ws://" + addr + "/api", Password: "testpass", AllowPlain: true})
			if err != nil {
				t.Fatal("connect:", err)
			}
			defer c.Close()
			events := make(chan Event, 256)
			go c.Run(events)
			var version string
			var scratch *Buffer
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
						for i := range buffers {
							if strings.HasSuffix(buffers[i].Name, "scratch") {
								scratch = &buffers[i]
							}
						}
					case "hotlist":
						sawHotlist = true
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
			if err := c.Input(scratch.ID, "/print -buffer scratch live line"); err != nil {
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
			if err := c.Read(scratch.ID); err != nil {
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
