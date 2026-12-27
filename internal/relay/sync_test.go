package relay

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

// Exercise the actual WebSocket framing without a listening TCP socket.
type pipeUpgrade struct {
	*httptest.ResponseRecorder
	conn net.Conn
	rw   *bufio.ReadWriter
}

func (p pipeUpgrade) Hijack() (net.Conn, *bufio.ReadWriter, error) { return p.conn, p.rw, nil }

func TestWeeChatInitialSync(t *testing.T) {
	for _, v := range []string{"0.1.0", "0.2.0", "0.3.0", "0.6.0", "0.7.0"} {
		t.Run(v, func(t *testing.T) {
			client, server := net.Pipe()
			defer client.Close()
			defer server.Close()
			server.SetDeadline(time.Now().Add(4 * time.Second))
			done := make(chan struct{})
			inputDone := make(chan struct{})
			go func() {
				defer close(done)
				rw := bufio.NewReadWriter(bufio.NewReader(server), bufio.NewWriter(server))
				req, err := http.ReadRequest(rw.Reader)
				if err != nil {
					t.Error(err)
					return
				}
				websocket.Handler(func(ws *websocket.Conn) {
					var batch []request
					if v == "0.1.0" || v == "0.2.0" {
						batch = make([]request, 4)
						for i := range batch {
							if err := websocket.JSON.Receive(ws, &batch[i]); err != nil {
								t.Error(err)
								return
							}
						}
					} else if err := websocket.JSON.Receive(ws, &batch); err != nil {
						t.Error(err)
						return
					}
					if len(batch) != 4 || batch[1].ID != "snapshot" || batch[2].Request != "POST /api/sync" {
						t.Error(batch)
						return
					}
					if apiNumber(v) >= 0x0600 && batch[1].Request != "GET /api/buffers?lines=0&nicks=false&colors=ansi" {
						t.Error(batch[1])
					}
					opts := batch[2].Body.(map[string]any)
					_, typing := opts["typing"]
					_, options := opts["options"]
					if options != (v == "0.7.0") {
						t.Error(opts)
					}
					if v == "0.6.0" {
						for _, event := range []string{"upgrade", "upgrade_ended"} {
							if err := websocket.JSON.Send(ws, Response{Event: event}); err != nil {
								t.Error(err)
								return
							}
						}
						var probe request
						if err := websocket.JSON.Receive(ws, &probe); err != nil || probe.Request != "GET /api/version" {
							t.Error(err, probe)
							return
						}
						websocket.JSON.Send(ws, Response{RequestID: probe.ID, Request: probe.Request, Type: "version", Body: json.RawMessage(`{"relay_api_version":"0.7.0","weechat_version":"5.0.0-dev","weechat_version_number":83886080}`)})
						var next []request
						if err := websocket.JSON.Receive(ws, &next); err != nil || len(next) != 3 || next[0].ID != "snapshot" || next[1].Body.(map[string]any)["typing"] != true {
							t.Error(err, next)
							return
						}
						websocket.JSON.Send(ws, Response{RequestID: "snapshot", Type: "buffers", Body: json.RawMessage("[]")})
						websocket.JSON.Send(ws, Response{RequestID: "sync", Code: 204})
					}
					if typing != (v == "0.7.0") || opts["input"] != false || opts["nicks"] != true {
						t.Error(opts)
					}
					if v == "0.6.0" || v == "0.7.0" {
						if v == "0.7.0" {
							websocket.JSON.Send(ws, Response{RequestID: "snapshot", Type: "buffers", Body: json.RawMessage("[]")})
						}
						var window request
						if err := websocket.JSON.Receive(ws, &window); err != nil || window.ID != "window:1" || window.Request != "GET /api/buffers/7?lines=-1000&lines_free=-100&nicks=true&colors=ansi" {
							t.Errorf("history: %v %v", window, err)
							return
						}
						websocket.JSON.Send(ws, Response{Type: "buffer", RequestID: window.ID, Body: json.RawMessage(`{"id":7,"lines":[{"id":42,"displayed":true,"message":"new"}]}`)})
						var input request
						if err := websocket.JSON.Receive(ws, &input); err != nil || input.Request != "POST /api/input" || input.Body.(map[string]any)["buffer_id"] != float64(7) || input.Body.(map[string]any)["command"] != "/help join" {
							t.Errorf("wrong target or input: %+v %v", input, err)
							return
						}
						websocket.JSON.Send(ws, Response{RequestID: input.ID, Request: input.Request, Code: 204})
						var reads []request
						if err := websocket.JSON.Receive(ws, &reads); err != nil || len(reads) != 2 || reads[0].ID == reads[1].ID {
							t.Errorf("read batch: %+v %v", reads, err)
							return
						}
						for i, want := range []string{"/buffer set unread", "/hotlist remove"} {
							body := reads[i].Body.(map[string]any)
							if reads[i].Request != "POST /api/input" || body["buffer_id"] != float64(7) || body["command"] != want {
								t.Errorf("read operation %d: %+v", i, reads[i])
							}
						}
						for i := 1; i >= 0; i-- {
							websocket.JSON.Send(ws, Response{RequestID: reads[i].ID, Request: reads[i].Request, Code: 204})
						}
						for _, body := range []string{`{"id":7,"last_read_line_id":41}`, `{"id":7,"last_read_line_id":42}`} {
							var verify request
							if err := websocket.JSON.Receive(ws, &verify); err != nil || verify.Request != "GET /api/buffers/7?lines=0&nicks=false" {
								t.Errorf("marker check: %v %v", verify, err)
								return
							}
							websocket.JSON.Send(ws, Response{Type: "buffer", RequestID: verify.ID, Body: json.RawMessage(body)})
						}
						select {
						case <-inputDone:
						case <-time.After(4 * time.Second):
							t.Error("input not acknowledged")
						}
					}
					if v == "0.7.0" {
						for _, event := range []string{"buffer_closed", "buffer_opened"} {
							websocket.JSON.Send(ws, Response{Event: event, BufferID: 8, Type: "buffer", Body: json.RawMessage(`{"id":8}`)})
							var layout request
							if err := websocket.JSON.Receive(ws, &layout); err != nil || layout.ID != "layout" || layout.Request != "GET /api/buffers?lines=0&nicks=false&colors=ansi" {
								t.Errorf("%s layout refresh: %v %v", event, layout, err)
								return
							}
						}
						websocket.JSON.Send(ws, Response{Event: "buffer_lines_filtered", BufferID: 7, Type: "buffer", Body: json.RawMessage(`{"id":7}`)})
						var refresh request
						if err := websocket.JSON.Receive(ws, &refresh); err != nil || refresh.ID != "filters:7" || refresh.Request != "GET /api/buffers/7?lines=-1000&colors=ansi" {
							t.Errorf("filter refresh: %+v %v", refresh, err)
						}
					}
				}).ServeHTTP(pipeUpgrade{httptest.NewRecorder(), server, rw}, req)
			}()
			cfg, err := websocket.NewConfig("ws://localhost/api", "irkki://app")
			if err != nil {
				t.Fatal(err)
			}
			ws, err := websocket.NewClient(cfg, client)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			c := &Client{onDemand: true, ctx: ctx, cancel: cancel, transport: client, ws: ws, pending: map[string]chan Response{}, info: serverInfo{API: apiNumber(v)}}
			c.typing.Store(typingSupported(c.info.API))
			events := make(chan Event, 8)
			go c.Run(events)
			if v == "0.6.0" || v == "0.7.0" {
				for e := range events {
					if e.Err != nil {
						t.Error(e.Err)
						break
					}
					if e.Response.RequestID == "snapshot" && v == "0.7.0" || e.Response.RequestID == "sync" && v == "0.6.0" {
						var w Windows
						w.Reset(c, []Buffer{{ID: 7}})
						w.Queue(7, SelectedWindow)
						if h, ok := w.Accept((<-events).Response); !h || !ok {
							t.Error("could not load selected buffer")
						}
						err := c.Input(7, "/help join")
						if err == nil {
							err = ReadThrough(c, 7, time.Now(), "relay:7:42")
						}
						close(inputDone)
						if err != nil {
							t.Error(err)
						}
						break
					}
				}
			}
			<-done
			c.Close()
			for range events {
			}
			if v == "0.6.0" && (!c.OptionsAvailable() || !c.TypingAvailable() || c.upgrading.Load()) {
				t.Fatal("upgrade did not reset capabilities")
			}
		})
	}
}
