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

	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/webbridge"
)

// Access is fixed for the lifetime of a listener. All populated dimensions
// must match. Network selectors use stable profile IDs, never display labels.
type Access struct {
	ReadOnly, Commands, Moderate bool
	// OTR shares decrypted OTR conversations and lets guests verify them.
	OTR bool
	// NoStatus keeps server buffers to the host.
	NoStatus                    bool
	Networks, Servers, Channels []string
}

func matches(list []string, name string) bool {
	return len(list) == 0 || name != "" && slices.Contains(list, name)
}

func (p Access) Allows(profile, server, channel string, private bool) bool {
	return matches(p.Networks, profile) && matches(p.Servers, server) && (private || matches(p.Channels, channel))
}

func (c Config) ValidateAccess() error {
	if c.OTR && !c.Queries {
		return errors.New("-otr needs private queries")
	}
	// Private conversations are outside a channel filter.
	if c.OTR && len(c.Channels) > 0 {
		return errors.New("-otr cannot be combined with -channel")
	}
	if c.ReadOnly && (c.OTR || c.Queries || c.SyncReads || c.Commands || c.Moderate) {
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
	if s.sharesStatus() {
		caps = append(caps, statusVersion)
	}
	if s.access.ReadOnly {
		return append(caps, "read-only")
	}
	caps = append(caps, "send", "me")
	if s.queries {
		caps = append(caps, "query", "msg", "notice", "ctcp")
	}
	// Services accounts are network-wide.
	if s.queries && len(s.access.Channels) == 0 {
		caps = append(caps, "service")
	}
	if s.manages() {
		caps = append(caps, hostVersion, netsVersion, serversVersion, serverTypesVersion, certVersion)
	}
	// Closing needs -commands for a channel and -queries for a private chat.
	if s.access.Commands || s.queries {
		caps = append(caps, "close")
	}
	if s.syncReads {
		caps = append(caps, "read")
	}
	if s.access.OTR && otr.Available() {
		caps = append(caps, "otr")
	}
	// "args" covers join keys and part or kick reasons.
	if s.access.Commands || s.access.Moderate {
		caps = append(caps, "args")
	}
	if s.access.Commands {
		caps = append(caps, "join", "part", "topic", "invite")
		// WHOIS can include other channel names. NICK and AWAY affect the
		// entire network.
		if len(s.access.Channels) == 0 {
			caps = append(caps, "nick", "whois", "away")
		}
	}
	if s.access.Moderate {
		caps = append(caps, "op", "deop", "voice", "devoice", "kick", "ban", "unban", "mode")
	}
	return caps
}

// forGuest leaves the host's Irkki window out for a guest that didn't ask.
func forGuest(snap webbridge.Snapshot, window bool) webbridge.Snapshot {
	if !window {
		snap.Networks = slices.DeleteFunc(slices.Clone(snap.Networks), func(n webbridge.Network) bool {
			return slices.ContainsFunc(n.Buffers, func(b webbridge.Buffer) bool { return b.Host })
		})
	}
	return snap
}

// Server buffers name channels, so a channel filter withholds them.
func (s *Server) sharesStatus() bool {
	return !s.access.NoStatus && len(s.access.Channels) == 0
}

// inScope applies the channel filter to targets named in a command's arguments.
func (s *Server) inScope(m webbridge.Action, b webbridge.Buffer) bool {
	list := s.access.Channels
	if len(list) == 0 {
		return true
	}
	switch m.Kind {
	case "join":
		return matches(list, m.Name)
	case "part", "mode":
		return m.Name == "" || matches(list, m.Name)
	case "invite":
		return m.Args == "" || matches(list, m.Args)
	case "notice", "ctcp":
		return matches(list, m.Name) || slices.ContainsFunc(b.Members, func(member webbridge.Member) bool { return member.Nick == m.Name })
	}
	return true
}

// outsideChannel reports whether a command can run from a private conversation.
func outsideChannel(m webbridge.Action) bool {
	switch m.Kind {
	case "join", "nick", "away", "notice", "ctcp", "otr", "service", "close":
		return true
	case "invite":
		return m.Args != ""
	case "mode":
		return m.Name != ""
	}
	return false
}

func (s *Server) visible(n webbridge.Network, b webbridge.Buffer) bool {
	if b.Private && (!s.queries || s.access.ReadOnly) {
		return false
	}
	// The window names every network, so any filter withholds it.
	if b.Host {
		return s.manages() && len(s.access.Networks) == 0
	}
	if b.Status {
		return s.sharesStatus() && s.access.Allows(n.ProfileID, b.Server, "", true)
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
	m := webbridge.Action{Kind: kind, Network: op.Network, Buffer: op.Buffer, Target: op.Target, Name: op.Name, Args: op.Args}
	if op.Buffer == 0 || !(m.Valid() || m.ValidRelayTopic() || m.ValidRelayCommand()) {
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
	if kind == "close" && target == 0 {
		target = b.Close
	}
	if err != nil || !found || b.Status || b.Private && !outsideChannel(m) || !b.Private && kind == "otr" || target != op.Target {
		refuse(w, codeStale)
		return
	}
	if kind == "close" && (b.Private && !s.queries || !b.Private && !s.access.Commands) {
		w.WriteHeader(403)
		return
	}
	if !s.inScope(m, b) {
		w.WriteHeader(403)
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
			// A lookup changes nothing, so there is no delivery to doubt.
			code := failureCode(err)
			if code == codeUnknown {
				code = ""
			}
			refuse(w, code)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(lines)
		return
	}
	// Older guests expect 204, so replies are sent only when asked for.
	if provider, ok := s.source.(webbridge.ReplyProvider); ok && r.Header.Get(repliesHeader) == repliesVersion && webbridge.Replies(kind) {
		lines, err := provider.ActReplies(ctx, m)
		if err != nil {
			refuse(w, failureCode(err))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(lines)
		return
	}
	if err := controller.Act(ctx, m); err != nil {
		refuse(w, failureCode(err))
		return
	}
	w.WriteHeader(204)
}
