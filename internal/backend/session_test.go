package backend

import (
	"context"
	"github.com/rnocx/irkki/internal/relay"
	"testing"
)

func TestFailedDialReturnsNilSession(t *testing.T) {
	for _, kind := range []string{"injected", "injected-api", "weechat", "unknown"} {
		c, err := Connect(context.Background(), kind, relay.Config{URL: "invalid"})
		if c != nil || err == nil {
			t.Fatal("failed dial returned typed nil interface", kind)
		}
	}
}
