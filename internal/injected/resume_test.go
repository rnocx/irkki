package injected

// Picking the session up again after the connection, or the computer, stopped.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/relay"
)

type resumeFake struct {
	mu      sync.Mutex
	streams int
	events  []chan string
	server  *httptest.Server
	// hook, when set, may answer a request itself.
	hook     func(http.ResponseWriter, *http.Request) bool
	missed   bool
	failNets atomic.Bool
}

func (f *resumeFake) say(text string, at int64) {
	f.emit("message", fmt.Sprintf(`{"serverId":"net","channel":"#go","nick":"bob","message":%q,"timestamp":%d}`, text, at))
}

func (f *resumeFake) emit(name, data string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.events {
		c <- "event: " + name + "\ndata: " + data + "\n\n"
	}
}

// drop cuts every connection the server holds.
func (f *resumeFake) drop() { f.server.CloseClientConnections() }

func (f *resumeFake) streamCount() int { f.mu.Lock(); defer f.mu.Unlock(); return f.streams }

func (f *resumeFake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-RateLimit-Remaining", "1000")
	w.Header().Set("X-RateLimit-Reset", "60")
	f.mu.Lock()
	hook := f.hook
	f.mu.Unlock()
	if hook != nil && hook(w, r) {
		return
	}
	switch r.URL.Path {
	case "/api/v1/events":
		c := make(chan string, 8)
		f.mu.Lock()
		f.streams++
		f.events = append(f.events, c)
		f.mu.Unlock()
		defer func() {
			f.mu.Lock()
			f.events = slices.DeleteFunc(f.events, func(o chan string) bool { return o == c })
			f.mu.Unlock()
		}()
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "event: ready\ndata: {}\n\n")
		w.(http.Flusher).Flush()
		for {
			select {
			case block := <-c:
				io.WriteString(w, block)
				w.(http.Flusher).Flush()
			case <-r.Context().Done():
				return
			}
		}
	case "/api/v1/networks":
		if f.failNets.Load() {
			http.Error(w, `{"error":"bad gateway"}`, http.StatusBadGateway)
			return
		}
		io.WriteString(w, `{"networks":[{"id":"net","name":"Libera","state":{"status":"connected","nickname":"alice"}}]}`)
	case "/api/v1/networks/net/channels":
		io.WriteString(w, `{"channels":[{"name":"#go"}]}`)
	case "/api/v1/networks/net/members":
		io.WriteString(w, `{"members":[]}`)
	case "/api/v1/networks/net/messages":
		f.mu.Lock()
		missed := f.missed
		f.mu.Unlock()
		// The gap is longer than a page, so it is only reached from the
		// point where history stopped.
		lines, next := `{"nick":"bob","text":"before","timestamp":1000}`, "null"
		switch {
		case r.URL.Query().Get("target") != "#go":
			lines = ""
		case missed && r.URL.Query().Get("before") == "":
			lines, next = `{"nick":"bob","text":"after","timestamp":3000}`, `"older"`
		case missed:
			lines += `,{"nick":"bob","text":"missed","timestamp":2000}`
		}
		io.WriteString(w, `{"messages":[`+lines+`],"nextBefore":`+next+`}`)
	default:
		io.WriteString(w, `{}`)
	}
}

type idleCounter struct {
	*http.Transport
	closed atomic.Int32
}

func (t *idleCounter) CloseIdleConnections() {
	t.closed.Add(1)
	t.Transport.CloseIdleConnections()
}

// watched is what a frontend would have seen.
type watched struct {
	mu     sync.Mutex
	states []string
	lines  map[string]bool
}

func (w *watched) read(f func() bool) bool { w.mu.Lock(); defer w.mu.Unlock(); return f() }

func (w *watched) last() (state string) {
	w.read(func() bool {
		if len(w.states) > 0 {
			state = w.states[len(w.states)-1]
		}
		return true
	})
	return state
}

func startResume(t *testing.T, tune func(*apiClient), hook ...func(http.ResponseWriter, *http.Request) bool) (*resumeFake, *watched, *idleCounter) {
	t.Helper()
	f := &resumeFake{}
	if len(hook) > 0 {
		f.hook = hook[0]
	}
	server := httptest.NewServer(f)
	f.server = server
	ctx, cancel := context.WithCancel(context.Background())
	transport := &idleCounter{Transport: &http.Transport{}}
	c := statusClient()
	c.ctx, c.cancel, c.done = ctx, cancel, make(chan struct{})
	c.api = &apiClient{base: server.URL, httpClient: &http.Client{Transport: transport}, retryBase: 20 * time.Millisecond}
	if tune != nil {
		tune(c.api)
	}
	w := &watched{lines: map[string]bool{}}
	events := make(chan relay.Event, 64)
	finished := make(chan struct{})
	go c.Run(events)
	go func() {
		defer close(finished)
		for e := range events {
			w.mu.Lock()
			switch e.Response.Type {
			case "sync-state":
				var s SyncState
				if json.Unmarshal(e.Response.Body, &s) == nil {
					w.states = append(w.states, s.State)
				}
			case "line":
				var l relay.Line
				if json.Unmarshal(e.Response.Body, &l) == nil {
					w.lines[l.Message] = true
				}
			case "buffer":
				var b relay.Buffer
				if json.Unmarshal(e.Response.Body, &b) == nil {
					for _, l := range b.Lines {
						w.lines[l.Message] = true
					}
				}
			}
			w.mu.Unlock()
		}
	}()
	t.Cleanup(func() {
		cancel()
		server.CloseClientConnections()
		server.Close()
		<-finished
	})
	eventually(t, "the first sync", func() bool { return w.last() == SyncConnected && w.read(func() bool { return w.lines["before"] }) })
	return f, w, transport
}

func TestAPIFailedGapFillIsRetried(t *testing.T) {
	f, w, transport := startResume(t, nil)
	f.failNets.Store(true)
	f.mu.Lock()
	f.missed = true
	f.mu.Unlock()
	f.drop()
	eventually(t, "a second stream", func() bool { return f.streamCount() > 1 })
	if transport.closed.Load() == 0 {
		t.Error("idle connections were kept after the stream was lost")
	}
	eventually(t, "incomplete sync", func() bool { return w.last() == SyncPartial })
	// A line that arrives while the gap is still open must not hide the gap.
	f.say("after", 3000)
	eventually(t, "the live line", func() bool { return w.read(func() bool { return w.lines["after"] }) })
	if w.last() == SyncConnected {
		t.Fatal("reported connected with the gap unfilled")
	}
	f.failNets.Store(false)
	eventually(t, "the missed line", func() bool { return w.read(func() bool { return w.lines["missed"] }) })
	eventually(t, "connected", func() bool { return w.last() == SyncConnected })
}

func TestAPIWakeRestartsTheStream(t *testing.T) {
	var skew atomic.Int64
	f, w, _ := startResume(t, func(a *apiClient) {
		a.wakeEvery = 10 * time.Millisecond
		a.now = func() time.Time { return time.Now().Add(time.Duration(skew.Load())) }
	})
	time.Sleep(50 * time.Millisecond)
	if n := f.streamCount(); n != 1 {
		t.Fatalf("%d streams before any sleep", n)
	}
	skew.Store(int64(time.Hour))
	eventually(t, "a new stream", func() bool { return f.streamCount() == 2 })
	eventually(t, "connected", func() bool {
		return w.read(func() bool { return slices.Contains(w.states, SyncReconnecting) }) && w.last() == SyncConnected
	})
}

func TestSlept(t *testing.T) {
	start := time.Now()
	for _, c := range []struct {
		after time.Duration
		want  bool
	}{{5 * time.Second, false}, {20 * time.Second, false}, {time.Minute, true}, {-time.Hour, false}} {
		if got := slept(start, start.Add(c.after), 5*time.Second); got != c.want {
			t.Errorf("slept after %v = %v", c.after, got)
		}
	}
}

// A channel that filled must not be read again from the start when another one
// is tried again: the joins in it would be repeated in the history's wording.
func TestAPIRetryDoesNotRepeatWhatAlreadyFilled(t *testing.T) {
	var failing, joined atomic.Bool
	var failed atomic.Int32
	f, w, _ := startResume(t, nil, func(rw http.ResponseWriter, r *http.Request) bool {
		target := r.URL.Query().Get("target")
		switch {
		case r.URL.Path == "/api/v1/networks/net/channels":
			io.WriteString(rw, `{"channels":[{"name":"#go"},{"name":"#bad"}]}`)
		case target == "#bad" && failing.Load():
			failed.Add(1)
			http.Error(rw, `{"error":"bad gateway"}`, http.StatusBadGateway)
		case target == "#bad":
			io.WriteString(rw, `{"messages":[{"nick":"bob","text":"bad history","timestamp":2000}]}`)
		case target == "#go" && joined.Load():
			io.WriteString(rw, `{"messages":[{"nick":"carol","type":"join","text":"carol has joined","timestamp":4000}]}`)
		default:
			return false
		}
		return true
	})
	failing.Store(true)
	f.drop()
	eventually(t, "the fill to fail", func() bool { return failed.Load() > 0 && f.streamCount() > 1 })
	// Sent until it is seen: the stream may still be opening.
	eventually(t, "the live join", func() bool {
		f.emit("join", `{"serverId":"net","channel":"#go","nick":"carol","timestamp":4000}`)
		return w.read(func() bool { return w.lines["carol joined #go"] })
	})
	joined.Store(true)
	failing.Store(false)
	eventually(t, "connected", func() bool {
		return w.last() == SyncConnected && w.read(func() bool { return w.lines["bad history"] })
	})
	if w.read(func() bool { return w.lines["carol has joined"] }) {
		t.Fatal("the join was added a second time")
	}
}

func TestAPIPrivateGapIsRetried(t *testing.T) {
	var gap, failed atomic.Bool
	f, w, _ := startResume(t, nil, func(rw http.ResponseWriter, r *http.Request) bool {
		switch {
		case r.URL.Path == "/api/v1/networks/net/buffers":
			io.WriteString(rw, `{"queries":["carol"]}`)
		case r.URL.Query().Get("target") != "carol":
			return false
		case !gap.Load():
			io.WriteString(rw, `{"messages":[{"nick":"carol","text":"hello","timestamp":1000}]}`)
		case failed.CompareAndSwap(false, true):
			http.Error(rw, `{"error":"bad gateway"}`, http.StatusBadGateway)
		default:
			io.WriteString(rw, `{"messages":[{"nick":"carol","text":"missed in private","timestamp":2000}]}`)
		}
		return true
	})
	eventually(t, "the private history", func() bool { return w.read(func() bool { return w.lines["hello"] }) })
	gap.Store(true)
	f.drop()
	eventually(t, "the private gap", func() bool { return w.read(func() bool { return w.lines["missed in private"] }) })
}

func TestInjectedRetryMissingReadStateAndMembers(t *testing.T) {
	for _, endpoint := range []string{"read-state", "members"} {
		t.Run(endpoint, func(t *testing.T) {
			var fail atomic.Bool
			f, w, _ := startResume(t, nil, func(rw http.ResponseWriter, r *http.Request) bool {
				if strings.HasSuffix(r.URL.Path, "/"+endpoint) && fail.Load() {
					http.Error(rw, "{}", 503)
					return true
				}
				return false
			})
			fail.Store(true)
			f.drop()
			eventually(t, "partial sync", func() bool { return w.last() == SyncPartial })
			fail.Store(false)
			eventually(t, "recovered sync", func() bool { return w.last() == SyncConnected })
		})
	}
}
