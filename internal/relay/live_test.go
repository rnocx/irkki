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
