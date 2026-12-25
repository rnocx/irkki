package session

// Leaving a channel on an Injected account, and getting it back.

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
)

// channelFake is injectedFake with its own idea of which channels the account
// is in on network 1. Like an IRC server, it says nothing about a join for a
// channel the account is already in.
type channelFake struct {
	*injectedFake
	chmu      sync.Mutex
	joined    map[string]bool
	partFails bool
	streams   int
}

func (f *channelFake) join(ch string) {
	f.chmu.Lock()
	in := f.joined[ch]
	f.joined[ch] = true
	f.chmu.Unlock()
	if !in {
		f.emit("join", map[string]any{"serverId": "1", "channel": ch, "nick": "me", "timestamp": time.Now().UnixMilli()})
	}
}

func (f *channelFake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	reply := func(status int, body string) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-RateLimit-Remaining", "100")
		w.Header().Set("X-RateLimit-Reset", "60")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
	switch r.URL.Path {
	case "/api/v1/networks/1/messages":
		var lines []string
		if r.URL.Query().Get("target") == "#blcknd" {
			for i := range 25 {
				lines = append(lines, fmt.Sprintf(`{"nick":"bob","text":"old %d","timestamp":%d}`, i, 1000+i))
			}
		}
		reply(200, `{"messages":[`+strings.Join(lines, ",")+`],"nextBefore":null}`)
		return
	case "/api/v1/events":
		f.chmu.Lock()
		f.streams++
		f.chmu.Unlock()
	case "/api/v1/networks/1/channels":
		f.chmu.Lock()
		var list []string
		for ch := range f.joined {
			list = append(list, `{"name":"`+ch+`"}`)
		}
		f.chmu.Unlock()
		reply(200, `{"channels":[`+strings.Join(list, ",")+`]}`)
		return
	case "/api/v1/networks/1/join":
		reply(200, `{"ok":true}`) // tests say for themselves when the join lands
		return
	case "/api/v1/networks/1/part":
		f.chmu.Lock()
		fails := f.partFails
		if !fails {
			delete(f.joined, "#blcknd")
		}
		f.chmu.Unlock()
		if fails {
			reply(502, `{"error":"bad gateway"}`)
			return
		}
		f.emit("part", map[string]any{"serverId": "1", "channel": "#blcknd", "nick": "me", "timestamp": time.Now().UnixMilli()})
		reply(200, `{"ok":true}`)
		return
	}
	f.injectedFake.ServeHTTP(w, r)
}

// connectChannels connects to a channelFake whose account is in joined, with
// closed already marked closed from an earlier session.
func connectChannels(t *testing.T, joined []string, closed ...string) (*Manager, *Network, *channelFake, *httptest.Server) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	f := &channelFake{injectedFake: &injectedFake{scopes: []string{"read", "send", "manage"}, nets: []map[string]any{fakeNetwork("1", "Libera")}}, joined: map[string]bool{}}
	for _, ch := range joined {
		f.joined[ch] = true
	}
	srv := httptest.NewServer(f)
	p := core.Profile{ID: "i1", Name: "Injected", Backend: "injected-api", Address: strings.TrimPrefix(srv.URL, "http://"), DisableTLS: true, Nick: "me"}
	if len(closed) > 0 {
		settings := core.BufferSettings{Closed: map[string]bool{}}
		for _, ch := range closed {
			settings.Closed[ch] = true
		}
		p.SetBufferSettings("relay:id:1", settings)
	}
	m := NewManager()
	m.Lock()
	n := m.Connect(p, "inj_pat_test", "")
	m.Unlock()
	t.Cleanup(func() {
		m.Shutdown()
		srv.CloseClientConnections()
		srv.Close()
	})
	locked(t, m, "the channels", func() bool {
		g := m.Network("i1/relay/id:1")
		return g != nil && n.Status == "Connected · Injected"
	})
	locked(t, m, "the event stream", func() bool { f.mu.Lock(); defer f.mu.Unlock(); return len(f.events) > 0 })
	return m, n, f, srv
}

func group(m *Manager) *Network { return m.Network("i1/relay/id:1") }

func shown(m *Manager, ch string) bool { return slices.Contains(group(m).Buffers(), ch) }

func closedFlag(m *Manager, ch string) bool {
	g := group(m)
	return g.Closed.Has(g.State.Roster, ch)
}

func serverSays(m *Manager, text string) bool {
	for _, e := range group(m).State.Buffer("Server").Entries {
		if strings.Contains(e.Text, text) {
			return true
		}
	}
	return false
}

func TestInjectedLeftChannelReturnsWhenJoinedElsewhere(t *testing.T) {
	m, _, f, _ := connectChannels(t, []string{"#blcknd", "#other"})
	var focused []string
	m.Lock()
	m.OnOwnJoin = func(_ *Network, ch string) { focused = append(focused, ch) }
	group(m).CloseBuffer("#blcknd")
	m.Unlock()
	locked(t, m, "the part to be confirmed", func() bool { return !closedFlag(m, "#blcknd") && !shown(m, "#blcknd") })
	f.join("#blcknd")
	locked(t, m, "the channel to come back", func() bool { return shown(m, "#blcknd") })
	m.Lock()
	defer m.Unlock()
	if len(focused) != 0 {
		t.Errorf("a join made elsewhere asked for focus: %v", focused)
	}
}

func TestInjectedOwnJoinReopensAndFocusesWhenAsked(t *testing.T) {
	m, _, f, _ := connectChannels(t, []string{"#other"}, "#blcknd")
	var focused []string
	m.Lock()
	m.OnOwnJoin = func(_ *Network, ch string) { focused = append(focused, ch) }
	group(m).JoinFocus = "#blcknd"
	m.Unlock()
	f.join("#blcknd")
	locked(t, m, "the channel", func() bool { return shown(m, "#blcknd") && !closedFlag(m, "#blcknd") })
	m.Lock()
	defer m.Unlock()
	if !slices.Equal(focused, []string{"#blcknd"}) {
		t.Errorf("focus asked for %v", focused)
	}
}

func TestInjectedReopenShowsAHeldChannel(t *testing.T) {
	m, _, _, _ := connectChannels(t, []string{"#blcknd", "#other"}, "#blcknd")
	locked(t, m, "the other channel", func() bool { return shown(m, "#other") })
	m.Lock()
	defer m.Unlock()
	g := group(m)
	if shown(m, "#blcknd") {
		t.Fatal("a closed channel came back by itself")
	}
	// The flag may be gone already while the buffer is still held back.
	g.Closed.Reopen(g.State.Roster, "#blcknd")
	if !g.Reopen("#blcknd") || !shown(m, "#blcknd") {
		t.Fatal("reopening did not bring the held channel back")
	}
	if name, ok := g.InChannel("#BLCKND"); !ok || name != "#blcknd" {
		t.Fatalf("InChannel = %q, %v", name, ok)
	}
}

func TestInjectedFailedPartIsReportedAndStaysClosed(t *testing.T) {
	m, _, f, srv := connectChannels(t, []string{"#blcknd", "#other"})
	locked(t, m, "the channel", func() bool { return shown(m, "#blcknd") })
	f.chmu.Lock()
	f.partFails = true
	f.chmu.Unlock()
	m.Lock()
	group(m).CloseBuffer("#blcknd")
	m.Unlock()
	locked(t, m, "the failure to be reported", func() bool { return serverSays(m, "Could not leave #blcknd") })
	srv.CloseClientConnections()
	locked(t, m, "a second stream", func() bool { f.chmu.Lock(); defer f.chmu.Unlock(); return f.streams > 1 })
	f.join("#after") // held until the gap is filled
	locked(t, m, "the gap fill", func() bool { return shown(m, "#after") })
	m.Lock()
	defer m.Unlock()
	if shown(m, "#blcknd") || !closedFlag(m, "#blcknd") {
		t.Fatal("a channel closed on purpose came back while still joined")
	}
}

func TestInjectedChannelGoneDuringAGapLosesItsClosedMark(t *testing.T) {
	m, _, f, srv := connectChannels(t, []string{"#blcknd", "#other"})
	locked(t, m, "the channel", func() bool { return shown(m, "#blcknd") })
	f.chmu.Lock()
	f.partFails = true
	f.chmu.Unlock()
	m.Lock()
	group(m).CloseBuffer("#blcknd")
	m.Unlock()
	locked(t, m, "the failure to be reported", func() bool { return serverSays(m, "Could not leave #blcknd") })
	// Left on the website while nothing was listening.
	f.chmu.Lock()
	delete(f.joined, "#blcknd")
	f.chmu.Unlock()
	srv.CloseClientConnections()
	locked(t, m, "the mark to go", func() bool { return !closedFlag(m, "#blcknd") })
}

func TestInjectedUnseenJoinIsReported(t *testing.T) {
	m, _, _, _ := connectChannels(t, []string{"#other"})
	locked(t, m, "the channel", func() bool { return shown(m, "#other") })
	m.Lock()
	m.JoinWait = 50 * time.Millisecond
	g := group(m)
	g.JoinFocus = "#banned"
	m.Unlock()
	g.ConfirmJoin("Server", "#other")
	g.ConfirmJoin("Server", "#banned")
	locked(t, m, "the notice", func() bool { return serverSays(m, "#banned has not appeared") })
	m.Lock()
	defer m.Unlock()
	if serverSays(m, "#other has not appeared") || g.JoinFocus != "" {
		t.Fatalf("JoinFocus = %q", g.JoinFocus)
	}
}

func TestInjectedStatusFollowsTheStream(t *testing.T) {
	m, n, _, srv := connectChannels(t, []string{"#other"})
	srv.CloseClientConnections()
	locked(t, m, "reconnecting", func() bool {
		return n.Status == "Reconnecting · Injected" && group(m).Status == "Reconnecting · "+group(m).Label()
	})
	locked(t, m, "connected again", func() bool {
		return n.Status == "Connected · Injected" && group(m).Status == "Connected · "+group(m).Label()
	})
}

// A channel held back since the last run gets no line events, so showing it
// has to read what arrived meanwhile.
func TestInjectedReopenedChannelHasWhatWasSaidWhileHeld(t *testing.T) {
	m, _, f, _ := connectChannels(t, []string{"#blcknd", "#other"}, "#blcknd")
	has := func(buffer, text string) bool {
		return slices.ContainsFunc(group(m).State.Buffer(buffer).Entries, func(e core.Entry) bool { return strings.Contains(e.Text, text) })
	}
	waitHistory := func() bool {
		for _, b := range group(m).relayS.parked {
			if len(b.Lines) >= 25 {
				return true
			}
		}
		return false
	}
	locked(t, m, "the held history", waitHistory)
	say := func(channel, text string) {
		f.emit("message", map[string]any{"serverId": "1", "channel": channel, "nick": "bob", "message": text, "timestamp": time.Now().UnixMilli()})
	}
	say("#blcknd", "said while held")
	say("#other", "after it")
	locked(t, m, "the later line", func() bool { return has("#other", "after it") })
	m.Lock()
	group(m).Reopen("#blcknd")
	m.Unlock()
	locked(t, m, "the line said while held", func() bool { return has("#blcknd", "said while held") })
}
