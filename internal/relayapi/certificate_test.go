//go:build !noweb

package relayapi

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/certpin"
	"github.com/rnocx/irkki/internal/webbridge"
)

type certSource struct {
	fakeControl
	pinned []certpin.Fingerprint
	valid  bool
	seen   any
}

func (f *certSource) HostCertificate(context.Context, string) (webbridge.Certificate, error) {
	report := certpin.Report{Server: "irc.example.org:6697", Subject: strings.Repeat("ä", 500), SHA256: certpin.Fingerprint{7}}
	if !f.valid {
		report.Codes, report.Problems = []string{certpin.Expired}, []string{"expired"}
	}
	for range 100 {
		report.Names = append(report.Names, "name.example.org")
	}
	return webbridge.Certificate{Report: report, Seen: "the profile"}, nil
}

func (f *certSource) HostPin(_ context.Context, _ string, seen any, print certpin.Fingerprint) (string, error) {
	f.pinned, f.seen = append(f.pinned, print), seen
	return "", nil
}

func (f *certSource) HostUnpin(context.Context, string) (string, error) { return "", nil }

// Only a certificate the host showed this guest can be pinned, once.
func TestCertificateOffers(t *testing.T) {
	source := &certSource{}
	s := &Server{source: source, salt: []byte("salt"), access: Access{Commands: true}}
	_, profiles, err := s.hostNetworks(t.Context(), source)
	if err != nil || len(profiles) == 0 {
		t.Fatal(profiles, err)
	}
	var id string
	for hidden := range profiles {
		id = hidden
		break
	}
	guest := &session{}
	call := func(who *session, verb, body, remote string) (int, string) {
		r := httptest.NewRequest("POST", prefix+"host/server-"+verb, strings.NewReader(body))
		r.RemoteAddr = remote
		w := httptest.NewRecorder()
		s.certificate(t.Context(), who, w, r, verb)
		return w.Code, w.Body.String()
	}
	const here = "127.0.0.1:1"
	code, body := call(guest, "cert", `{"id":"`+id+`"}`, here)
	if code != 200 || guest.offer == nil || !strings.Contains(body, guest.offer.token) {
		t.Fatal(code, body)
	}
	if len(body) > 16<<10 || strings.Contains(body, "the profile") {
		t.Error("reply", len(body))
	}
	if _, body := call(guest, "cert", `{"id":"`+id+`"}`, here); !strings.Contains(body, "busy") {
		t.Error("no pause between handshakes", body)
	}
	token, print := guest.offer.token, guest.offer.fingerprint.String()
	pin := func(offer, sha string) string {
		return `{"id":"` + id + `","offer":"` + offer + `","sha256":"` + sha + `"}`
	}
	other := certpin.Fingerprint{8}.String()
	for name, attempt := range map[string]struct {
		who  *session
		body string
	}{"another guest": {&session{}, pin(token, print)}, "another offer": {guest, pin("nope", print)}, "another certificate": {guest, pin(token, other)}} {
		if _, body := call(attempt.who, "pin", attempt.body, here); !strings.Contains(body, "offer-expired") {
			t.Error(name, body)
		}
	}
	if code, _ := call(guest, "pin", pin(token, print), "203.0.113.5:1"); code != 400 {
		t.Error("pinned over an unencrypted link", code)
	}
	if len(source.pinned) != 0 {
		t.Fatal("pinned", source.pinned)
	}
	if _, body := call(guest, "pin", pin(token, print), here); strings.Contains(body, "code") {
		t.Fatal(body)
	}
	if len(source.pinned) != 1 || source.pinned[0] != (certpin.Fingerprint{7}) || source.seen != "the profile" {
		t.Fatal(source.pinned, source.seen)
	}
	if _, body := call(guest, "pin", pin(token, print), here); !strings.Contains(body, "offer-expired") {
		t.Error("an offer was used twice", body)
	}
	source.valid, s.certAt = true, s.certAt.Add(-certInterval)
	if _, body := call(guest, "cert", `{"id":"`+id+`"}`, here); strings.Contains(body, `"offer"`) || guest.offer != nil {
		t.Error("a valid certificate was offered for pinning", body)
	}
	for _, access := range []Access{{}, {ReadOnly: true, Commands: true}, {Commands: true, Channels: []string{"#go"}}, {Commands: true, Servers: []string{"x"}}} {
		w := httptest.NewRecorder()
		(&Server{source: source, access: access}).certificate(t.Context(), guest, w, httptest.NewRequest("POST", prefix+"host/server-cert", strings.NewReader(`{"id":"x"}`)), "cert")
		if w.Code != 403 {
			t.Error(access, w.Code)
		}
	}
}
