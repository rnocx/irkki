package injected

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/share"
)

func TestStage5Diagnostics(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &apiClient{base: "https://example.invalid", token: "private-canary", paced: true}
		c := &Client{api: a}
		c.streamLive.Store(true)
		c.syncPhase.Store(SyncPartial)
		c.background.items = []lazyHistory{{id: 1}}
		c.background.active = true
		c.background.retrying = 1
		report := func() string {
			s := core.NetworkSnapshot{Online: true}
			ApplyDiagnostics(&s, c)
			return s.Report()
		}
		calls := 0
		a.httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			if !strings.Contains(report(), "1 active") {
				t.Error("missing active send")
			}
			time.Sleep(23 * time.Millisecond)
			h := http.Header{}
			h.Set("X-RateLimit-Remaining", "68")
			h.Set("X-RateLimit-Reset", "12")
			return &http.Response{StatusCode: 204, Body: http.NoBody, Header: h}, nil
		})}
		if err := a.request(t.Context(), "POST", "/private-canary/messages", map[string]string{"text": "private-canary"}, nil); err != nil {
			t.Fatal(err)
		}
		got := report()
		for _, want := range []string{"23 ms (API)", "HTTP 204", "119/120 free", "29/30 free", "68 left", "3 pending", "Partially synchronized", "Stream: Live", "0 active"} {
			if !strings.Contains(got, want) {
				t.Fatalf("missing %s in %s", want, got)
			}
		}
		if calls != 1 || strings.Contains(got, "private-canary") {
			t.Fatal(got)
		}
		a.cooldown = time.Now().Add(10 * time.Second)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan error, 1)
		go func() { done <- a.request(ctx, "POST", "/messages", nil, nil) }()
		synctest.Wait()
		if got = report(); !strings.Contains(got, "1 waiting") || !strings.Contains(got, "Retry in: 10s") {
			t.Fatal(got)
		}
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		time.Sleep(time.Minute)
		got = report()
		if calls != 1 || !strings.Contains(got, "0 waiting") || !strings.Contains(got, "30/30 free") || strings.Contains(got, "API window") || strings.Contains(got, "Retry in") {
			t.Fatal(got)
		}
	})
}

func TestStage5Expiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		a := &apiClient{wakeEvery: time.Hour}
		a.account.Token.ExpiresAt, _ = json.Marshal(time.Now().Add(8 * 24 * time.Hour))
		c := &Client{ctx: ctx, api: a, events: make(chan relay.Event, 10)}
		go c.watchWake(ctx, make(chan struct{}, 1))
		synctest.Wait()
		if len(c.events) != 0 {
			t.Fatal("early warning")
		}
		for _, tc := range []struct {
			hours int
			want  string
		}{{25, "week"}, {144, "24 hours"}, {24, "expired"}} {
			time.Sleep(time.Duration(tc.hours) * time.Hour)
			synctest.Wait()
			if len(c.events) != 1 {
				t.Fatalf("expected one warning, got %d", len(c.events))
			}
			r := (<-c.events).Response
			if r.Type != "injected-expiry" || !strings.Contains(string(r.Body), tc.want) {
				t.Fatal(string(r.Body))
			}
		}
		if level, _ := expiryWarning(0, time.Now()); level != 0 {
			t.Fatal("warning for absent expiry")
		}
	})
}

func TestStage5Art(t *testing.T) {
	row := strings.Repeat("█", 133) + " "
	got, err := ArtMessages("   /\\   \r\n\r\n\x0304,01   \n/quit\n" + row + "\n")
	if err != nil || !slices.Equal(got, []string{"   /\\   ", " ", "\x0304,01   ", "/quit", row}) {
		t.Fatal(got, err)
	}
	for _, bad := range []string{"good\n" + row + "x", strings.Repeat("a\n", 201), "foo\x00bar", "  \n"} {
		if v, err := ArtMessages(bad); err == nil || v != nil {
			t.Fatal("accepted invalid art")
		}
	}
	if !strings.Contains(PasteEstimate(31, 2*time.Second), "1m0s") {
		t.Fatal("incorrect duration")
	}
}

func TestStage5PacedArtDelivery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := statusClient()
		b := c.open("net", "#art")
		var delivered []string
		var sent []time.Time
		c.api = &apiClient{base: "https://example.invalid", paced: true, httpClient: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			var msg struct{ Target, Text string }
			if err := json.NewDecoder(r.Body).Decode(&msg); err != nil || r.URL.Path != "/api/v1/networks/net/messages" || msg.Target != "#art" {
				t.Fatal("unexpected art request", err, r.URL.Path)
			}
			sent = append(sent, time.Now())
			delivered = append(delivered, msg.Text)
			return &http.Response{StatusCode: 204, Body: http.NoBody}, nil
		})}}
		rows, err := ArtMessages("/quit\n\n" + strings.Repeat("  \x0301,05██   \n", 31))
		if err != nil {
			t.Fatal(err)
		}
		err = share.SendPaced(t.Context(), rows, core.PasteSpacing, func(row string) error { return c.Input(b.wire.ID, share.LiteralDraft(row)) }, nil)
		if err != nil || !slices.Equal(rows, delivered) || len(sent) != 33 || sent[30].Sub(sent[0]) < time.Minute {
			t.Fatalf("art delivery: %v, %d rows", err, len(sent))
		}
	})
}
