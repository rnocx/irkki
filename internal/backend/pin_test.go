package backend

import (
	"context"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/certpin"
	"github.com/rnocx/irkki/internal/relay"
)

// WeeChat and Injected each build their own TLS settings, and must keep a pin.
func TestBackendsHonourAPinnedCertificate(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		http.Error(w, "no", http.StatusUnauthorized)
	}))
	defer server.Close()
	pin := certpin.Of(server.Certificate())
	for kind, url := range map[string]string{
		"weechat":  "wss://" + strings.TrimPrefix(server.URL, "https://") + "/api",
		"injected-api": strings.TrimPrefix(server.URL, "https://"),
	} {
		try := func(want certpin.Fingerprint, pinned bool) (error, int32) {
			config := &tls.Config{}
			if pinned {
				certpin.Apply(config, want)
			} else {
				// A caller can't switch verification off by itself.
				config.InsecureSkipVerify = true
			}
			before := requests.Load()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			client, err := Connect(ctx, kind, relay.Config{URL: url, Password: "hunter2", TLS: config})
			if err == nil {
				client.Close()
			}
			return err, requests.Load() - before
		}
		if err, n := try(pin, false); certpin.ChainOf(err) == nil || n != 0 {
			t.Error(kind, "unpinned:", n, err)
		}
		if err, n := try(certpin.Fingerprint{1}, true); certpin.ChainOf(err) == nil || n != 0 {
			t.Error(kind, "wrong pin:", n, err)
		}
		if err, n := try(pin, true); n == 0 {
			t.Error(kind, "pinned:", err)
		}
	}
}
