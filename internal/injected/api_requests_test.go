package injected

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestAPIRateLimitRetryAndCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		a := &apiClient{base: "https://example.invalid", httpClient: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			status, body := 200, `{"ok":true}`
			h := make(http.Header)
			if calls == 1 {
				status = 429
				body = `{"code":"rate_limited","error":"slow down"}`
				h.Set("Retry-After", "8")
			}
			return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(body))}, nil
		})}}
		start := time.Now()
		if err := a.request(t.Context(), http.MethodPost, "/api/v1/networks/net/messages", map[string]string{"text": "hello"}, nil); err != nil {
			t.Fatal(err)
		}
		if calls != 2 || time.Since(start) != 8*time.Second {
			t.Fatalf("calls=%d elapsed=%s", calls, time.Since(start))
		}
		a.cooldown = time.Now().Add(time.Minute)
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if err := a.request(ctx, http.MethodGet, "/api/v1/networks", nil, nil); err == nil {
			t.Fatal("cooldown ignored cancellation")
		}
		if calls != 2 {
			t.Fatal("canceled request reached server")
		}
	})
}

func TestAPIRequestPacing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &apiClient{paced: true}
		start := time.Now()
		if err := a.wait(t.Context(), true); err != nil {
			t.Fatal(err)
		}
		if err := a.wait(t.Context(), false); err != nil {
			t.Fatal(err)
		}
		if time.Since(start) != 500*time.Millisecond {
			t.Fatal("read pacing missing")
		}
		// Four sends may go together, the fifth waits for the bucket to drain.
		for range 3 {
			if err := a.wait(t.Context(), true); err != nil {
				t.Fatal(err)
			}
		}
		// Only the 500ms request spacing applies, not the 1.5s send interval.
		if time.Since(start) != 2*time.Second {
			t.Fatalf("a burst of sends was held back until %v", time.Since(start))
		}
		// Over a longer run the bucket drains at one send per interval.
		for range 16 {
			if err := a.wait(t.Context(), true); err != nil {
				t.Fatal(err)
			}
		}
		if got := time.Since(start); got < 16*apiSendInterval {
			t.Fatalf("20 sends finished after %v, faster than the server drains them", got)
		}
	})
}

func TestAPISessionCancellationStopsDialogRequests(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	a := &apiClient{ctx: ctx, base: "https://example.invalid", httpClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("closed session made a request")
		return nil, nil
	})}}
	if err := a.request(context.Background(), http.MethodGet, "/api/v1/networks", nil, nil); err == nil {
		t.Fatal("closed session accepted request")
	}
}

func TestAPIBurstsWhileBudgetRemainsThenPaces(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &apiClient{paced: true}
		h := http.Header{}
		h.Set("X-RateLimit-Remaining", "30")
		h.Set("X-RateLimit-Reset", "60")
		a.observeWindow(&http.Response{Header: h})
		start := time.Now()
		for i := 0; i < 10; i++ {
			if err := a.wait(t.Context(), false); err != nil {
				t.Fatal(err)
			}
		}
		if time.Since(start) != 0 {
			t.Fatalf("requests with budget left were delayed by %s", time.Since(start))
		}
		// Ten left is under the reserve, so spacing returns.
		if err := a.wait(t.Context(), false); err != nil {
			t.Fatal(err)
		}
		if err := a.wait(t.Context(), false); err != nil {
			t.Fatal(err)
		}
		if time.Since(start) != 500*time.Millisecond {
			t.Fatalf("reserve not paced: %s", time.Since(start))
		}
		// A new window restores the burst.
		time.Sleep(time.Minute)
		h.Set("X-RateLimit-Remaining", "120")
		a.observeWindow(&http.Response{Header: h})
		at := time.Now()
		for i := 0; i < 5; i++ {
			if err := a.wait(t.Context(), false); err != nil {
				t.Fatal(err)
			}
		}
		if time.Since(at) != 0 {
			t.Fatal("new window still paced")
		}
	})
}

func TestAPIPacingWithoutRateLimitHeadersKeepsFixedSpacing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &apiClient{paced: true}
		a.observeWindow(&http.Response{Header: http.Header{}})
		start := time.Now()
		for i := 0; i < 4; i++ {
			if err := a.wait(t.Context(), false); err != nil {
				t.Fatal(err)
			}
		}
		if time.Since(start) != 1500*time.Millisecond {
			t.Fatalf("elapsed %s", time.Since(start))
		}
	})
}
