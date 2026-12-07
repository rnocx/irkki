package injected

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func post(t *testing.T, h *Handoff, host string, form url.Values) int {
	t.Helper()
	req, _ := http.NewRequest("POST", "http://"+h.Addr()+"/h", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if host != "" {
		req.Host = host
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestHandoffAcceptsOnlyTheNonceHolderOnce(t *testing.T) {
	h, err := StartHandoff()
	if err != nil {
		t.Fatal(err)
	}
	h.verify = func(_ context.Context, token string) (ImportedSession, error) {
		return ImportedSession{Token: token, Username: "alex"}, nil
	}
	if !strings.Contains(h.Snippet(), "injected_token") || !strings.Contains(h.Snippet(), h.Addr()) || strings.Contains(h.Snippet(), "?n=") {
		t.Fatal("snippet should post a form to the listener, never put the token in a URL")
	}
	if got := post(t, h, "", url.Values{"n": {"wrong"}, "t": {"tok"}}); got != 403 {
		t.Fatalf("wrong nonce = %d", got)
	}
	if got := post(t, h, "evil.example", url.Values{"n": {h.nonce}, "t": {"tok"}}); got != 404 {
		t.Fatalf("rebound host = %d", got)
	}
	if got := post(t, h, "", url.Values{"n": {h.nonce}, "t": {"has space"}}); got != 400 {
		t.Fatalf("bad token = %d", got)
	}
	resp, err := http.Get("http://" + h.Addr() + "/h?n=" + h.nonce + "&t=tok")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Fatalf("GET accepted: %d", resp.StatusCode)
	}
	if got := post(t, h, "", url.Values{"n": {h.nonce}, "t": {"good.token"}}); got != 200 {
		t.Fatalf("valid post = %d", got)
	}
	if got := post(t, h, "", url.Values{"n": {h.nonce}, "t": {"second"}}); got != 409 {
		t.Fatalf("second post = %d", got)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	session, err := h.Wait(ctx)
	if err != nil || session.Token != "good.token" || session.Username != "alex" {
		t.Fatalf("%+v %v", session, err)
	}
}

func TestHandoffTimesOutAndRejectsUnverifiedSessions(t *testing.T) {
	h, _ := StartHandoff()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := h.Wait(ctx); err == nil {
		t.Fatal("expected timeout")
	}
	h, _ = StartHandoff()
	h.verify = func(context.Context, string) (ImportedSession, error) { return ImportedSession{}, context.Canceled }
	post(t, h, "", url.Values{"n": {h.nonce}, "t": {"tok"}})
	if _, err := h.Wait(context.Background()); err == nil {
		t.Fatal("unverified session accepted")
	}
}
