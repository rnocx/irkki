//go:build !noweb

package relayapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/webbridge"
)

// Access is fixed for the lifetime of a listener. All populated dimensions
// must match. Network selectors use stable profile IDs, never display labels.
type Access struct {
	ReadOnly, Commands, Moderate bool
	Networks, Servers, Channels  []string
}

func matches(list []string, name string) bool {
	return len(list) == 0 || name != "" && slices.Contains(list, name)
}

func (p Access) Allows(profile, server, channel string, private bool) bool {
	return matches(p.Networks, profile) && matches(p.Servers, server) && (private || matches(p.Channels, channel))
}

func (c Config) ValidateAccess() error {
	if c.ReadOnly && (c.Queries || c.SyncReads || c.Commands || c.Moderate) {
		return errors.New("-read-only cannot be combined with write permissions")
	}
	for _, list := range [][]string{c.Networks, c.Servers, c.Channels} {
		for _, v := range list {
			if v == "" || strings.ContainsAny(v, " \t\r\n\x00") {
				return errors.New("empty or invalid relay filter")
			}
		}
	}
	for _, ch := range c.Channels {
		if !strings.ContainsAny(ch[:1], "#&!+") {
			return errors.New("use an exact channel name, such as -channel=#go")
		}
	}
	return nil
}

func (s *Server) capabilities() []string {
	caps := []string{"history", pagesVersion}
	if s.access.ReadOnly {
		return append(caps, "read-only")
	}
	caps = append(caps, "send", "me")
	if s.queries {
		caps = append(caps, "query", "msg")
	}
	if s.syncReads {
		caps = append(caps, "read")
	}
	if s.access.Commands {
		caps = append(caps, "join", "part", "topic")
		// WHOIS can include other channel names. NICK affects the entire network.
		if len(s.access.Channels) == 0 {
			caps = append(caps, "nick", "whois")
		}
	}
	if s.access.Moderate {
		caps = append(caps, "op", "deop", "voice", "devoice", "kick")
	}
	return caps
}

func (s *Server) visible(n webbridge.Network, b webbridge.Buffer) bool {
	if b.Private && (!s.queries || s.access.ReadOnly) {
		return false
	}
	name := b.Label
	if name == "" {
		name = b.Name
	}
	return s.access.Allows(n.ProfileID, b.Server, name, b.Private)
}

// Apply the same restrictions to requests with guessed or stale IDs as to
// published snapshots. A read-only guest always addresses history by ID.
func (s *Server) lookup(snap webbridge.Snapshot, network, id uint64) (webbridge.Buffer, bool) {
	b, ok := snap.Lookup(network, id)
	if ok {
		for _, n := range snap.Networks {
			if n.ID == network && s.visible(n, b) {
				if s.access.ReadOnly {
					b.Target, b.ReadTarget = 0, 0
				}
				return b, true
			}
		}
	}
	return webbridge.Buffer{}, false
}

// Only the fixed routes in ServeHTTP can invoke this handler. Never accept
// an operation name or a raw backend command from the request body.
func (s *Server) action(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	kind := strings.TrimPrefix(r.URL.Path, prefix)
	controller, ok := s.source.(webbridge.Controller)
	if !ok || !slices.Contains(s.capabilities(), kind) {
		w.WriteHeader(403)
		return
	}
	var op operation
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	d.DisallowUnknownFields()
	if d.Decode(&op) != nil || d.Decode(new(any)) != io.EOF {
		w.WriteHeader(400)
		return
	}
	m := webbridge.Action{Kind: kind, Network: op.Network, Buffer: op.Buffer, Target: op.Target, Name: op.Name}
	if op.Buffer == 0 || !(m.Valid() || m.ValidRelayTopic()) {
		w.WriteHeader(400)
		return
	}
	if kind == "join" && !matches(s.access.Channels, op.Name) {
		w.WriteHeader(403)
		return
	}
	ctx, stop := context.WithTimeout(ctx, 9*time.Second)
	defer stop()
	snap, err := s.source.View(ctx, op.Network, op.Buffer, 1)
	b, found := s.lookup(snap, op.Network, op.Buffer)
	target := b.Target
	if kind == "read" {
		target = b.ReadTarget
	}
	if err != nil || !found || b.Private || target != op.Target {
		w.WriteHeader(409)
		return
	}
	if kind == "whois" {
		provider, ok := s.source.(webbridge.WhoisProvider)
		if !ok {
			w.WriteHeader(403)
			return
		}
		lines, err := provider.Whois(ctx, m)
		if err != nil {
			w.WriteHeader(409)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(lines)
		return
	}
	if controller.Act(ctx, m) != nil {
		w.WriteHeader(409)
		return
	}
	w.WriteHeader(204)
}
