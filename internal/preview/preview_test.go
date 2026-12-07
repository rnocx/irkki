package preview

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
)

func TestPublicPreviewAddressPolicy(t *testing.T) {
	for _, raw := range []string{"http://127.0.0.1/a", "http://10.0.0.1/", "http://[::1]/", "http://[::ffff:127.0.0.1]/", "http://169.254.169.254/latest/", "http://localhost/", "http://example.local/", "http://user:secret@example.com/", "file:///etc/passwd", "https://example.com:3000/"} {
		if _, err := publicURL(raw); err == nil {
			t.Fatalf("unsafe preview accepted: %s", raw)
		}
	}
	for _, raw := range []string{"100.64.0.1", "198.18.0.1", "::127.0.0.1", "2001:db8::1", "64:ff9b::7f00:1"} {
		if publicIP(netip.MustParseAddr(raw)) {
			t.Fatalf("unsafe address accepted: %s", raw)
		}
	}
	if _, err := publicURL("https://example.com/image.png"); err != nil {
		t.Fatal(err)
	}
}
func TestExplicitPageAndImageFetch(t *testing.T) {
	var imageRequests int
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/page":
			w.Header().Set("Content-Type", "text/html")
			io.WriteString(w, `<html><title>Fallback</title><meta property="og:title" content="A &amp; B"><meta name="description" content="Description"><meta property="og:image" content="/image"><script>throw new Error('never execute')</script></html>`)
		case "/image":
			imageRequests++
			w.Header().Set("Content-Type", "image/png")
			png.Encode(w, image.NewNRGBA(image.Rect(0, 0, 100, 50)))
		case "/large":
			w.Header().Set("Content-Type", "text/html")
			io.Copy(w, strings.NewReader(strings.Repeat("x", (1<<20)+1)))
		}
	}))
	defer srv.Close()
	f := &Fetcher{client: srv.Client(), validate: func(raw string) (*url.URL, error) { return url.Parse(raw) }}
	result, err := f.Page(context.Background(), srv.URL+"/page")
	if err != nil || result.Title != "A & B" || result.Description != "Description" || result.ImageURL != srv.URL+"/image" {
		t.Fatal(result, err)
	}
	if imageRequests != 0 {
		t.Fatal("page preview automatically fetched tracking image")
	}
	result, err = f.Image(context.Background(), result.ImageURL)
	if err != nil || result.Image.Bounds().Dx() != 100 || imageRequests != 1 {
		t.Fatal(result, err)
	}
	if _, err = f.Page(context.Background(), srv.URL+"/large"); err == nil {
		t.Fatal("unbounded HTML download")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = f.Page(ctx, srv.URL+"/page"); err == nil {
		t.Fatal("cancelled fetch continued")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }
func TestRedirectRechecksDestination(t *testing.T) {
	f := New()
	f.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 302, Header: http.Header{"Location": []string{"http://127.0.0.1/private"}}, Body: io.NopCloser(bytes.NewReader(nil)), Request: r}, nil
	})
	if _, err := f.Page(context.Background(), "https://example.com/"); err == nil {
		t.Fatal("private redirect accepted")
	}
}
