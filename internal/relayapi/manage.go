//go:build !noweb

package relayapi

import (
	"context"
	"encoding/json"
	"fmt"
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
