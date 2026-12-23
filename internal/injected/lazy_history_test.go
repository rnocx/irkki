package injected

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// historyOrder lists the targets whose history was asked for, in order.
func (f *fakeInjected) historyOrder() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.asked)
}

func manyQueries(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("friend%03d", i)
	}
	return out
}

func (w *frontend) count(prefix string) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := 0
	for target := range w.buffers {
		if strings.HasPrefix(target, prefix) {
			n++
		}
	}
	return n
}

// Every conversation is listed after a couple of requests, however many there
// are, and a spent rate limit leaves their history alone until one is opened.
func TestQueriesAreListedWithoutTheirHistory(t *testing.T) {
	f := newFake(t, false)
	f.queries = append(manyQueries(200), "alice")
	f.paced, f.remaining = true, "30" // within what background loading leaves alone
	c, w := startFake(t, f)
	eventually(t, "all conversations and channel history", func() bool {
		return w.count("friend") == 200 && w.count("alice") == 1 && w.has("#go", "unseen")
	})
	time.Sleep(300 * time.Millisecond)
	asked := f.historyOrder()
	slices.Sort(asked)
	if got := slices.Compact(asked); !slices.Equal(got, []string{"#go", "@status"}) {
		t.Fatalf("history asked for %q before anything was opened", got)
	}
	if got := len(f.called("GET", "/networks/7/read-state")); got != 1 {
		t.Errorf("read-state asked %d times", got)
	}
	// Opening one fetches it at once, whatever the budget.
	if _, err := c.Fetch(w.buffer("alice").ID, 100); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(f.historyOrder(), "alice") {
		t.Fatal("opening a conversation did not load it")
	}
}

// With budget to spare the rest load in the background, after the channels,
// those read most recently first, and unread lines come out of the read state.
func TestQueryHistoryLoadsInTheBackground(t *testing.T) {
	f := newFake(t, false)
	f.queries = append(manyQueries(20), "alice", "bea")
	f.markers["alice"] = time.Now().Add(-time.Hour).UnixMilli()
	f.markers["bea"] = time.Now().Add(-48 * time.Hour).UnixMilli()
	_, w := startFake(t, f)
	eventually(t, "every history", func() bool { return len(f.historyOrder()) >= 24 })
	asked := f.historyOrder()
	first := slices.IndexFunc(asked, func(s string) bool { return s != "#go" && s != "@status" })
	if first < 0 || slices.Contains(asked[first:], "#go") || slices.Contains(asked[first:], "@status") {
		t.Fatalf("a private conversation loaded before the channels: %q", asked)
	}
	if got := asked[first : first+2]; !slices.Equal(got, []string{"alice", "bea"}) {
		t.Errorf("background order starts %q, want the recently read first", got)
	}
	eventually(t, "unread from the read state", func() bool {
		w.mu.Lock()
		defer w.mu.Unlock()
		for _, line := range w.lines[w.buffers["alice"].ID] {
			if line.Message == "psst" && slices.Contains(line.Tags, "unread") {
				return true
			}
		}
		return false
	})
}

func TestListingQueriesLeavesRoomForNewBuffers(t *testing.T) {
	f := newFake(t, false)
	f.queries = manyQueries(600)
	f.paced, f.remaining = true, "30"
	c, w := startFake(t, f)
	eventually(t, "the note about the rest", func() bool { return w.has("@status", "are not listed") })
	f.emit("message", map[string]any{"nick": "stranger", "ident": "i", "hostname": "h", "channel": "me_", "message": "hello", "self": false})
	eventually(t, "a new conversation", func() bool { return w.has("stranger", "hello") })
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.buffers) > apiQueryRoom+1 {
		t.Errorf("%d buffers", len(c.buffers))
	}
}

func TestBackgroundRequestsYield(t *testing.T) {
	a := &apiClient{paced: true}
	blocked := func() bool {
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		defer cancel()
		return a.waitBackground(ctx) != nil
	}
	if blocked() {
		t.Fatal("an idle client held a background request")
	}
	a.nextBackground = time.Time{}
	a.busy = 1
	if !blocked() {
		t.Error("did not yield to a request under way")
	}
	a.busy = 0
	a.haveWindow, a.windowEnds, a.remaining = true, time.Now().Add(time.Minute), apiBackgroundReserve
	if !blocked() {
		t.Error("spent the reserve of the rate limit")
	}
	a.remaining, a.cooldown = 100, time.Now().Add(time.Minute)
	if !blocked() {
		t.Error("ignored a Retry-After")
	}
}
