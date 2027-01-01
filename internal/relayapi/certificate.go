//go:build !noweb

package relayapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/rnocx/irkki/internal/certpin"
	"github.com/rnocx/irkki/internal/webbridge"
)

const (
	offerLife    = 5 * time.Minute
	certInterval = 5 * time.Second
	maxCertText  = 256
)

// certOffer is a certificate as the host showed it to one guest.
type certOffer struct {
	token, profile string
	fingerprint    certpin.Fingerprint
	seen           any
	until          time.Time
}

// certificate shows, pins or unpins the certificate of a saved server. The host
// makes the handshake, and only a certificate it showed this guest can be
// pinned by them.
func (s *Server) certificate(ctx context.Context, session *session, w http.ResponseWriter, r *http.Request, verb string) {
	control, ok := s.source.(webbridge.HostControl)
	certs, shows := s.source.(webbridge.HostCertificates)
	if !s.manages() || !ok || !shows {
		w.WriteHeader(403)
		return
	}
	var ask HostPin
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	d.DisallowUnknownFields()
	if d.Decode(&ask) != nil || d.Decode(new(any)) != io.EOF || ask.ID == "" || (verb == "pin") != (ask.Offer != "" && ask.SHA256 != "") {
		w.WriteHeader(400)
		return
	}
	// A pin decides where a saved password goes, so it travels as one does.
	if verb == "pin" && r.TLS == nil && !s.trustProxy && !loopback(r.RemoteAddr) {
		w.WriteHeader(400)
		return
	}
	// Shorter than the guest's request timeout.
	ctx, stop := context.WithTimeout(ctx, 11*time.Second)
	defer stop()
	_, profiles, err := s.hostNetworks(ctx, control)
	if err != nil {
		w.WriteHeader(503) // nothing was changed
		return
	}
	reply := func(v any) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v)
	}
	id, found := profiles[ask.ID]
	if !found {
		reply(HostChanged{Code: "unknown-network"})
		return
	}
	switch verb {
	case "cert":
		s.mu.Lock()
		busy := s.certBusy || time.Since(s.certAt) < certInterval
		if !busy {
			s.certBusy, session.offer = true, nil
		}
		s.mu.Unlock()
		if busy {
			reply(HostCertificate{Code: "busy"})
			return
		}
		cert, err := certs.HostCertificate(ctx, id)
		s.mu.Lock()
		s.certBusy, s.certAt = false, time.Now()
		s.mu.Unlock()
		if err != nil {
			refuse(w, codeUnknown)
			return
		}
		if cert.Code != "" {
			reply(HostCertificate{Code: cert.Code})
			return
		}
		report := cert.Report
		out := HostCertificate{Server: shortText(report.Server), Subject: shortText(report.Subject), Issuer: shortText(report.Issuer),
			NotBefore: report.NotBefore, NotAfter: report.NotAfter, SHA256: report.SHA256.String(), Problems: report.Codes}
		for _, name := range report.Names[:min(len(report.Names), maxCertNames)] {
			out.Names = append(out.Names, shortText(name))
		}
		// Only a fingerprint is sent on, whatever was typed into tls_pin.
		pinned, err := certpin.Parse(cert.Pinned)
		if err == nil {
			out.Pinned = pinned.String()
		}
		if !report.Valid() && (err != nil || pinned != report.SHA256) {
			token := make([]byte, 16)
			if _, err := rand.Read(token); err != nil {
				refuse(w, codeUnknown)
				return
			}
			out.Offer = hex.EncodeToString(token)
			s.mu.Lock()
			session.offer = &certOffer{out.Offer, id, report.SHA256, cert.Seen, time.Now().Add(offerLife)}
			s.mu.Unlock()
		}
		reply(out)
	case "pin":
		asked, err := certpin.Parse(ask.SHA256)
		s.mu.Lock()
		offer := session.offer
		good := err == nil && offer != nil && offer.token == ask.Offer && offer.profile == id && offer.fingerprint == asked && time.Now().Before(offer.until)
		if good {
			session.offer = nil // single use
		}
		s.mu.Unlock()
		if !good {
			reply(HostChanged{Code: "offer-expired"})
			return
		}
		// The host's own copy is pinned, not the one sent back.
		code, err := certs.HostPin(ctx, id, offer.seen, offer.fingerprint)
		if err != nil {
			refuse(w, codeUnknown)
			return
		}
		if code == "busy" {
			s.mu.Lock()
			// A newer showing stays.
			if session.offer == nil {
				session.offer = offer
			}
			s.mu.Unlock()
		}
		reply(HostChanged{Code: code})
	case "unpin":
		code, err := certs.HostUnpin(ctx, id)
		if err != nil {
			refuse(w, codeUnknown)
			return
		}
		reply(HostChanged{Code: code})
	}
}

// shortText keeps a certificate's own text from crowding out the reply.
func shortText(text string) string {
	if len(text) <= maxCertText {
		return text
	}
	cut := maxCertText
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut] + "…"
}
