//go:build !noweb

package relayapi

import (
	"encoding/json"
	"testing"

	"github.com/rnocx/irkki/internal/webbridge"
)

func TestRelayReplay(t *testing.T) {
	// Cursors are deliberately non-consecutive and out of numeric order.
	prev := State{Epoch: "run", Revision: 1, Buffers: []Buffer{{Network: 1, ID: 2, Target: 3, Name: "#room", Lines: []Line{{Cursor: 41}}}}}
	next := State{Epoch: "run", Revision: 2, Buffers: []Buffer{{Network: 1, ID: 2, Target: 3, Name: "#room", HasOlder: true, Lines: []Line{{Cursor: 30}}}}}
	for _, tc := range []struct {
		name              string
		retained          []uint64
		filtered, private bool
		want              int
	}{
		{name: "both anchors", retained: []uint64{41, 8, 105, 30, 7}, want: 2},
		{name: "adjacent", retained: []uint64{41, 30}},
		{name: "expired", retained: []uint64{8, 105, 30}, want: -1},
		{name: "changed", retained: []uint64{41, 8, 105}, want: -1},
		{name: "duplicate", retained: []uint64{41, 8, 8, 30}, want: -1},
		{name: "filtered", retained: []uint64{41, 8, 30}, filtered: true, want: -1},
		{name: "private", retained: []uint64{41, 8, 30}, private: true, want: -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			feed := webbridge.NewFeed()
			defer feed.Close()
			server := Server{source: feed, queries: true}
			if tc.filtered {
				server.access.Channels = []string{"#other"}
			}
			b := webbridge.Buffer{ID: 2, Name: "#room", Target: 3, Private: tc.private}
			for _, cursor := range tc.retained {
				b.Lines = append(b.Lines, webbridge.Line{Cursor: cursor})
			}
			feed.Publish([]webbridge.Network{{ID: 1, Buffers: []webbridge.Buffer{b}}})
			extra := server.replay(t.Context(), prev, next)
			if (tc.filtered || tc.private) && len(extra) != 0 {
				t.Fatal("restricted history sent")
			}
			packet, err := json.Marshal(notice{Replay: extra})
			if err != nil {
				t.Fatal(err)
			}
			var wire notice
			if err := json.Unmarshal(packet, &wire); err != nil {
				t.Fatal(err)
			}
			data, err := marshalDelivery(prev, next, wire.Replay)
			if err != nil {
				t.Fatal(err)
			}
			var got Delivery
			if err := json.Unmarshal(data, &got); err != nil {
				t.Fatal(err)
			}
			lines, ok := got.Replay[2]
			if !ok || (lines == nil) != (tc.want < 0) || len(lines) != max(0, tc.want) {
				t.Fatalf("unexpected replay %s", data)
			}
			for i, l := range lines {
				if l.Cursor != tc.retained[i+1] {
					t.Fatal("replay order changed")
				}
			}
		})
	}
}

func TestRelayReplayScope(t *testing.T) {
	prev := State{Epoch: "a", Buffers: []Buffer{{Network: 1, ID: 2, Target: 3, Name: "#room", Lines: []Line{{Cursor: 5}}}}}
	for _, tc := range []struct {
		name   string
		change func(*State)
	}{
		{"new epoch", func(s *State) { s.Epoch = "b" }},
		{"target", func(s *State) { s.Buffers[0].Target++ }},
		{"network", func(s *State) { s.Buffers[0].Network++ }},
		{"group", func(s *State) { s.Buffers[0].Group++ }},
		{"private", func(s *State) { s.Buffers[0].Private = true }},
		{"overlap", func(s *State) { s.Buffers[0].Lines[0].Cursor = 5 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			next := State{Epoch: "a", Buffers: []Buffer{{Network: 1, ID: 2, Target: 3, Name: "#room", HasOlder: true, Lines: []Line{{Cursor: 12}}}}}
			tc.change(&next)
			if len(discontinuities(prev, next)) != 0 {
				t.Fatal("attempted replay outside the original channel window")
			}
		})
	}
}
