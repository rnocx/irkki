//go:build !noweb

package relayapi

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/version"
	"github.com/rnocx/irkki/internal/webbridge"
)

// manages reports whether guests may look after the host itself. A channel or
// server filter withholds it, as it does the other network-wide commands.
func (s *Server) manages() bool {
	return s.access.Commands && !s.access.ReadOnly && len(s.access.Channels) == 0 && len(s.access.Servers) == 0
}

// host answers one of HostReports. It takes nothing from the request beyond
// the route.
func (s *Server) host(ctx context.Context, asking *session, w http.ResponseWriter, r *http.Request) {
	if !s.manages() {
		w.WriteHeader(403)
		return
	}
	if r.URL.RawQuery != "" || r.ContentLength != 0 {
		w.WriteHeader(400)
		return
	}
	var reply HostReply
	row := func(at time.Time, format string, args ...any) {
		if len(reply.Rows) < maxHostRows {
			text := fmt.Sprintf(format, args...)
			reply.Rows = append(reply.Rows, HostRow{at, text[:min(len(text), maxHostRow)]})
		}
	}
	switch strings.TrimPrefix(r.URL.Path, prefix+"host/") {
	case "status":
		reply.Title = "Host status"
		row(time.Time{}, "Version    %s", version.Get().String())
		row(s.started, "Running since")
		row(time.Time{}, "Connected  %d", len(s.ClientDetails()))
	case "clients":
		reply.Title = "Host relay clients"
		for _, c := range s.ClientDetails() {
			note := ""
			if c.ID == asking.id {
				note = "  this connection"
			}
			row(c.Since, "#%-3s %s%s", c.ID, c.Address, note)
		}
	case "logins":
		reply.Title = "Host relay sign-ins"
		for _, l := range s.Logins() {
			row(l.At, "%s %s", l.Source, l.Result)
		}
		if len(reply.Rows) == 0 {
			row(time.Time{}, "No sign-ins since the listener started")
		}
	case "list":
		reporter, ok := s.source.(webbridge.HostReporter)
		if !ok {
			w.WriteHeader(403)
			return
		}
		ctx, stop := context.WithTimeout(ctx, 8*time.Second)
		defer stop()
		lines, err := reporter.HostList(ctx)
		if err != nil {
			refuse(w, codeUnknown)
			return
		}
		reply.Title = "Host relay list"
		for _, line := range lines {
			row(time.Time{}, "%s", line)
		}
	default:
		w.WriteHeader(404)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(reply)
}

// hostNetworks lists the networks this listener may change, keyed by an ID that
// doesn't reveal the profile.
func (s *Server) hostNetworks(ctx context.Context, control webbridge.HostControl) (HostNets, map[string]string, error) {
	reply, profiles := HostNets{}, map[string]string{}
	networks, err := control.HostNetworks(ctx)
	if err != nil {
		return reply, nil, err
	}
	for _, n := range networks {
		if !s.access.Allows(n.ProfileID, "", "", true) {
			continue
		}
		mac := hmac.New(sha256.New, s.salt)
		mac.Write([]byte(n.ProfileID))
		id := hex.EncodeToString(mac.Sum(nil)[:12])
		profiles[id] = n.ProfileID
		reply.Networks = append(reply.Networks, HostNet{id, n.Name, n.State, n.Network})
	}
	return reply, profiles, nil
}

// networks lists the host's networks, or with a verb changes one of them.
func (s *Server) networks(ctx context.Context, w http.ResponseWriter, r *http.Request, verb string) {
	control, ok := s.source.(webbridge.HostControl)
	if !s.manages() || !ok {
		w.WriteHeader(403)
		return
	}
	var change HostChange
	if verb == "" {
		if r.ContentLength != 0 {
			w.WriteHeader(400)
			return
		}
	} else {
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512))
		d.DisallowUnknownFields()
		if d.Decode(&change) != nil || d.Decode(new(any)) != io.EOF || change.ID == "" ||
			(verb == "join") != (change.Channel != "") || verb == "join" && !webbridge.ValidChannel(change.Channel) {
			w.WriteHeader(400)
			return
		}
	}
	// Shorter than the guest's request timeout, longer than a password read.
	ctx, stop := context.WithTimeout(ctx, 11*time.Second)
	defer stop()
	list, profiles, err := s.hostNetworks(ctx, control)
	if err != nil {
		w.WriteHeader(503) // nothing was changed
		return
	}
	var reply any = list
	if verb != "" {
		changed := HostChanged{Code: "unknown-network"}
		if profile, found := profiles[change.ID]; found {
			if changed.Code, err = control.HostChange(ctx, verb, profile, change.Channel); err != nil {
				refuse(w, codeUnknown)
				return
			}
		}
		reply = changed
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(reply)
}

// servers adds, edits or removes one of the host's saved servers.
func (s *Server) servers(ctx context.Context, w http.ResponseWriter, r *http.Request, verb string) {
	control, ok := s.source.(webbridge.HostControl)
	store, saves := s.source.(webbridge.HostServers)
	// A listener limited to some networks has no say over a new one.
	if !s.manages() || !ok || !saves || verb == "add" && len(s.access.Networks) > 0 {
		w.WriteHeader(403)
		return
	}
	var change HostServer
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10))
	d.DisallowUnknownFields()
	if d.Decode(&change) != nil || d.Decode(new(any)) != io.EOF || (verb == "add") != (change.ID == "") {
		w.WriteHeader(400)
		return
	}
	// Renaming would tell a filtered guest which names are taken elsewhere.
	if verb == "edit" && change.Name != nil && len(s.access.Networks) > 0 {
		w.WriteHeader(403)
		return
	}
	// A password crosses the network only encrypted. Behind a trusted proxy,
	// the proxy does that.
	if change.Password != nil && r.TLS == nil && !s.trustProxy && !loopback(r.RemoteAddr) {
		w.WriteHeader(400)
		return
	}
	ctx, stop := context.WithTimeout(ctx, 11*time.Second)
	defer stop()
	id := ""
	if verb != "add" {
		_, profiles, err := s.hostNetworks(ctx, control)
		if err != nil {
			w.WriteHeader(503) // nothing was changed
			return
		}
		var found bool
		if id, found = profiles[change.ID]; !found {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(HostChanged{Code: "unknown-network"})
			return
		}
	}
	code, err := store.HostServer(ctx, webbridge.ServerChange{Verb: verb, ProfileID: id, Type: change.Type, Name: change.Name, Address: change.Address,
		Nick: change.Nick, Account: change.Account, Password: change.Password, Join: change.Join})
	if err != nil {
		refuse(w, codeUnknown)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(HostChanged{Code: code})
}

func loopback(address string) bool {
	host, _, err := net.SplitHostPort(address)
	ip := net.ParseIP(host)
	return err == nil && ip != nil && ip.IsLoopback()
}
