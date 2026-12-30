//go:build integration && !noweb

package tui

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/relayapi"
)

// Run explicitly with go test -tags ci,integration -run '^TestRelayLoad$' -v ./internal/tui.
// Use the real host projection, HTTP login, incremental WebSocket and guest
// buffer installation. No IRC server, keychain, terminal draws or disk history.
func TestRelayLoad(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		channels, members, rate int
	}{
		{"distributed", 300, 100, 5000},
		{"peak", 300, 100, 20000},
		{"single", 1, 1000, 250},
		{"hot", 1, 1000, 1000},
	} {
		t.Run(tc.name, func(t *testing.T) { relayLoad(t, tc.channels, tc.members, tc.rate, 4) })
	}
}

func loadHost(t *testing.T, channels, members int) (*app, []*core.Buffer) {
	t.Helper()
	host, n := workflowFixture(t)
	n.profile.Backend = "weechat"
	n.status = "connected"
	n.relay = &webRelay{allowed: true}
	n.ids = map[relay.ID]string{}
	n.remote = map[string]relay.ID{}
	n.state.Scrollback = 10000
	buffers := make([]*core.Buffer, channels)
	for i := range buffers {
		label := fmt.Sprintf("#room%04d", i)
		name := "irc.load." + label
		id := relay.ID(i + 1)
		n.ids[id], n.remote[name] = name, id
		n.rememberMetadata(relay.Buffer{Name: name, ID: id, Local: map[string]string{"type": "channel", "plugin": "irc", "server": "load", "nick": "me", "channel": label}})
		roster := make([]irc.Member, members)
		roster[0].Nick = "me"
		for j := 1; j < members; j++ {
			roster[j].Nick = fmt.Sprintf("user%06d", i*members+j)
		}
		n.state.Roster.ReplaceMembers(name, roster)
		b := n.state.Buffer(name)
		for j := range 100 {
			b.Append(fmt.Sprintf("history %04d/%04d %s", i, j, strings.Repeat("x", 63)))
		}
		buffers[i] = b
	}
	host.nativeView = host.newWebView()
	host.nativeView.publish()
	t.Cleanup(host.nativeView.Close)
	return host, buffers
}

func TestRelaySustainedLoad(t *testing.T) {
	relayLoad(t, 300, 100, 20000, 20)
}

func relayLoad(t *testing.T, channels, members, rate, seconds int) {
	t.Helper()
	host, buffers := loadHost(t, channels, members)
	guest, n := workflowFixture(t)
	n.profile.Backend = "irkki"
	n.status = "connected"
	n.ids = map[relay.ID]string{}
	n.remote = map[string]relay.ID{}
	n.groups = map[string]relay.Group{}
	const secret = "synthetic test only"
	s, err := relayapi.Start(relayapi.Config{Address: "127.0.0.1:0", Verify: func(p string) bool { return p == secret }}, host.nativeView)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	started := time.Now()
	c, err := relayapi.Connect(t.Context(), relay.Config{URL: s.URL, Password: secret})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	n.relay = c
	events := make(chan relay.Event, 2)
	go c.Run(events)
	deadline := time.After(time.Duration(seconds+25) * time.Second)
	receive := func() []byte {
		t.Helper()
		select {
		case ev := <-events:
			if ev.Err != nil {
				t.Fatal(ev.Err)
			}
			return ev.Response.Body
		case <-deadline:
			t.Fatal("guest did not catch up")
			return nil
		}
	}
	initial := receive()
	guest.irkkiState(n, initial)
	startup := time.Since(started)
	var state relayapi.State
	if err := json.Unmarshal(initial, &state); err != nil || len(state.Buffers) != channels || len(n.remote) != channels {
		t.Fatal("incomplete initial snapshot", err, len(n.remote))
	}
	installed := make([]*core.Buffer, channels)
	for _, b := range state.Buffers {
		i, err := strconv.Atoi(strings.TrimPrefix(b.Name, "#room"))
		if err != nil || i < 0 || i >= channels || installed[i] != nil {
			t.Fatal("bad channel", b.Name)
		}
		name := n.ids[b.Binding()]
		installed[i] = n.state.Buffer(name)
		if len(installed[i].Entries) != 100 || len(n.state.Roster.Members(name)) != members {
			t.Fatal("missing history or members", name)
		}
	}
	t.Logf("%d channels, %d memberships, %d initial bytes, startup %v", channels, channels*members, len(initial), startup)
	total := rate * seconds
	seen := make([]bool, total+1)
	latencies := make([]time.Duration, 0, total)
	var apply []time.Duration
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	stop := make(chan struct{})
	defer close(stop)
	done := make(chan []time.Duration, 1)
	go func() {
		var publish []time.Duration
		sent := 0
		padding := strings.Repeat("a", 71)
		for sent < total {
			// Catch up to the offered rate after a slow host update.
			select {
			case <-stop:
				return
			case <-time.After(time.Until(start.Add(time.Duration(sent)*time.Second/time.Duration(rate) + 50*time.Millisecond))):
			}
			target := min(total, int(time.Since(start)*time.Duration(rate)/time.Second))
			now := time.Now()
			for sent < target {
				buffers[sent%channels].Add(core.Entry{At: now, Text: fmt.Sprintf("%08d %s", sent+1, padding), Unread: true, Live: true})
				sent++
			}
			host.nativeView.publish()
			publish = append(publish, time.Since(now))
		}
		done <- publish
	}()
	latest := make([]int, channels)
	last := 0
	for last < total {
		body := receive()
		at := time.Now()
		guest.irkkiState(n, body)
		arrived := time.Now()
		apply = append(apply, arrived.Sub(at))
		for i, b := range installed {
			for _, e := range b.Entries {
				if strings.HasPrefix(e.Text, "history ") {
					continue
				}
				if len(e.Text) != 80 || e.RelayCursor == 0 {
					t.Fatal("corrupt message", e)
				}
				seq, err := strconv.Atoi(e.Text[:8])
				if err != nil || seq < 1 || seq > total || (seq-1)%channels != i {
					t.Fatal("wrong message or destination", seq, i)
				}
				if seen[seq] {
					continue
				}
				if seq <= latest[i] {
					t.Fatal("out of order", seq, i)
				}
				latest[i] = seq
				seen[seq] = true
				latencies = append(latencies, arrived.Sub(e.At))
				last = max(last, seq)
			}
		}
	}
	elapsed := time.Since(start)
	pub := <-done
	runtime.ReadMemStats(&after)
	for i, b := range installed {
		want := total - (total-1-i)%channels
		if latest[i] != want || len(b.Entries) != 100 {
			t.Fatal("stale final window", i, latest[i], want)
		}
		for j, e := range b.Entries {
			ref := buffers[i].Entries[len(buffers[i].Entries)-100+j]
			if e.Text != ref.Text || e.RelayCursor != ref.RelayCursor {
				t.Fatal("bad final window", i, j)
			}
		}
	}
	slices.Sort(latencies)
	slices.Sort(apply)
	slices.Sort(pub)
	t.Logf("offered=%d/s observed=%d/%d unique elapsed=%v delivered=%.0f/s lag p50=%v p95=%v max=%v host=%d updates p95=%v guest=%d updates p95=%v allocated=%.0f MiB GC=%d", rate, len(latencies), total, elapsed, float64(len(latencies))/elapsed.Seconds(), latencies[len(latencies)/2], latencies[len(latencies)*95/100], latencies[len(latencies)-1], len(pub), pub[len(pub)*95/100], len(apply), apply[len(apply)*95/100], float64(after.TotalAlloc-before.TotalAlloc)/(1<<20), after.NumGC-before.NumGC)
	if channels == 1 {
		// Live snapshots may skip lines when more than 100 arrive in an
		// interval. Check what is still recoverable by explicit history.
		cursor := installed[0].Entries[0].RelayCursor
		remaining := total - 100
		recovered := 0
		for remaining > 0 {
			page, err := c.Older(state.Buffers[0].Binding(), cursor, 100)
			if err != nil || len(page.Lines) == 0 {
				t.Fatal("history", err)
			}
			for j, line := range page.Lines {
				seq := remaining - len(page.Lines) + 1 + j
				if line.Text != buffers[0].Entries[99+seq].Text {
					t.Fatal("unexpected history page", seq)
				}
				if !seen[seq] {
					recovered++
				}
			}
			cursor = page.Lines[0].Cursor
			remaining -= len(page.Lines)
			if !page.HasOlder {
				break
			}
		}
		t.Logf("explicit history recovered %d, still missing %d", recovered, total-len(latencies)-recovered)
		if remaining != max(0, total-1000) {
			t.Fatal("bad history boundary", remaining)
		}
	}
	if channels > 1 && len(latencies) != total {
		t.Errorf("missing %d distributed messages", total-len(latencies))
	}
}

// Hold message and roster sizes fixed while crossing the v1 state size cap.
// A partial index would silently hide whole channels.
func TestRelaySnapshotCapacity(t *testing.T) {
	for _, count := range []int{400, 500} {
		t.Run(strconv.Itoa(count), func(t *testing.T) {
			host, _ := loadHost(t, count, 100)
			const secret = "synthetic test only"
			server, err := relayapi.Start(relayapi.Config{Address: "127.0.0.1:0", Verify: func(p string) bool { return p == secret }}, host.nativeView)
			if err != nil {
				t.Fatal(err)
			}
			defer server.Stop()
			login := httptest.NewRequest("POST", "/api/v1/login", nil)
			login.SetBasicAuth("irkki", secret)
			w := httptest.NewRecorder()
			server.ServeHTTP(w, login)
			var auth struct{ Token string }
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &auth) != nil || auth.Token == "" {
				t.Fatal("login failed")
			}
			req := httptest.NewRequest("GET", "/api/v1/state", nil)
			req.Header.Set("Authorization", "Bearer "+auth.Token)
			w = httptest.NewRecorder()
			server.ServeHTTP(w, req)
			t.Logf("%d channels, %d memberships, HTTP %d, %d bytes", count, count*100, w.Code, w.Body.Len())
			if count == 500 && w.Code == 503 && w.Body.Len() == 0 {
				return
			}
			var state relayapi.State
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &state) != nil || len(state.Buffers) != count {
				t.Fatal("incomplete or unavailable state", w.Code)
			}
		})
	}
}
