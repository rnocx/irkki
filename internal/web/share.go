package web

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/share"
	"github.com/rnocx/irkki/internal/webbridge"
)

type sharingServer struct {
	defaults core.SharingDefaults
	slots    chan struct{}
	client   *http.Client
}

func newSharing(d core.SharingDefaults) sharingServer {
	if d.Litterbox == "" {
		d.Litterbox = share.LitterboxEndpoint
	}
	return sharingServer{defaults: d, slots: make(chan struct{}, 2)}
}

func (s sharingServer) describe(w http.ResponseWriter) {
	d := s.defaults
	hosts := map[string]string{}
	for service, endpoint := range map[string]string{"Jirafeau": d.Jirafeau, "Litterbox": d.Litterbox, "PrivateBin": d.PrivateBin} {
		if u, err := share.HTTPS(endpoint); err == nil {
			hosts[service] = u.Host
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"Default": d.Service, "Hosts": hosts})
}

type uploadRequest struct {
	Network, Buffer, Target         uint64
	Service, Expiry, Name, Password string
	Burn                            bool
}

func (m uploadRequest) valid() bool {
	if m.Network == 0 || m.Buffer == 0 || m.Target == 0 {
		return false
	}
	if m.Service == "PrivateBin" {
		return m.Name == "" && m.Password == "" && slices.Contains([]string{"5min", "10min", "1hour", "1day", "1week", "1month"}, m.Expiry)
	}
	return (m.Service == "Jirafeau" || (m.Service == "Litterbox" && m.Password == "")) && !m.Burn &&
		len(m.Name) <= 255 && strings.TrimSpace(m.Name) != "" && m.Name != "." && m.Name != ".." &&
		!strings.ContainsAny(m.Name, "/\\") && !strings.ContainsFunc(m.Name, unicode.IsControl)
}

// The first line is bounded JSON metadata. The remaining bytes come from the
// browser, never a path on the terminal host. Only the host chooses endpoints.
func (a *auth) upload(w http.ResponseWriter, r *http.Request) {
	s := a.findSession(r, false, true)
	if s == nil || r.Header.Get("X-Irkki-Session") != s.id {
		http.Error(w, "Session changed", 401)
		return
	}
	if _, ok := a.source.(webbridge.Sender); !ok {
		http.Error(w, "Read only", 403)
		return
	}
	key := r.Header.Get("Idempotency-Key")
	const headerLimit = 8192
	if r.Header.Get("Content-Type") != "application/octet-stream" || len(key) < 16 || len(key) > 64 || r.ContentLength <= 0 || r.ContentLength > share.MaxSize+headerLimit {
		http.Error(w, "Invalid upload or file over 32 MiB", 400)
		return
	}
	if !a.beginRequest(s, key) {
		http.Error(w, "Request pending or already handled", 409)
		return
	}
	defer a.finishRequest(s)
	select {
	case a.sharing.slots <- struct{}{}:
		defer func() { <-a.sharing.slots }()
	default:
		http.Error(w, "Other uploads in progress", 429)
		return
	}
	deadline := time.Now().Add(5 * time.Minute)
	ctx, cancel := context.WithDeadline(r.Context(), deadline)
	defer cancel()
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(deadline)
	_ = rc.SetWriteDeadline(deadline.Add(time.Second))
	// Revocation also interrupts a stalled browser body read. Finish the
	// callback before the HTTP server reuses the connection.
	interrupted := make(chan struct{})
	stop := context.AfterFunc(s.ctx, func() {
		defer close(interrupted)
		cancel()
		_ = rc.SetReadDeadline(time.Now())
	})
	defer func() {
		if !stop() {
			<-interrupted
		}
	}()
	reader := bufio.NewReaderSize(http.MaxBytesReader(w, r.Body, share.MaxSize+headerLimit), headerLimit)
	header, err := reader.ReadSlice('\n')
	size := r.ContentLength - int64(len(header))
	var m uploadRequest
	dec := json.NewDecoder(bytes.NewReader(header))
	dec.DisallowUnknownFields()
	if err != nil || !utf8.Valid(header) || dec.Decode(&m) != nil || dec.Decode(new(any)) != io.EOF || !m.valid() || size <= 0 || size > share.MaxSize || (m.Service == "PrivateBin" && size > share.MaxPasteBytes) {
		http.Error(w, "Invalid upload details or size", 400)
		return
	}
	d := a.sharing.defaults
	opts := share.Options{Service: m.Service, Expiry: m.Expiry, Endpoint: d.Jirafeau, UploadPassword: m.Password}
	if m.Service == "Litterbox" {
		opts.Endpoint = d.Litterbox
	}
	if m.Service != "PrivateBin" {
		if _, err := opts.Destination(); err != nil {
			http.Error(w, "Invalid service or expiry", 400)
			return
		}
	}
	// Finish reading before contacting the service so a truncated upload
	// never creates a partial share. At most two files are held at once.
	data := make([]byte, size)
	if _, err := io.ReadFull(reader, data); err != nil {
		http.Error(w, "Incomplete upload", 400)
		return
	}
	snap, err := a.source.View(ctx, m.Network, m.Buffer, 1)
	b, ok := snap.Lookup(m.Network, m.Buffer)
	if err != nil || !ok || b.Target != m.Target || s.ctx.Err() != nil {
		http.Error(w, "Conversation changed", 409)
		return
	}
	var link string
	if m.Service == "PrivateBin" {
		text, e := share.NormalizePaste(string(data))
		if e != nil || strings.TrimSpace(text) == "" {
			http.Error(w, "Invalid paste", 400)
			return
		}
		result, e := share.CreatePrivateBin(ctx, share.PrivateBinOptions{Server: d.PrivateBin, Expiry: m.Expiry, Burn: m.Burn}, text, a.sharing.client)
		link, err = result.URL, e
	} else {
		src := share.Source{Name: m.Name, Size: size, Open: func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil }}
		result, e := share.Upload(ctx, src, opts, a.sharing.client, nil)
		link, err = result.URL, e
	}
	if err != nil || ctx.Err() != nil || len(link) > 4096 || strings.ContainsFunc(link, unicode.IsSpace) || strings.ContainsFunc(link, unicode.IsControl) {
		http.Error(w, "Could not verify upload. The service may have received it.", 502)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(share.Result{URL: link})
}
