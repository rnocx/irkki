//go:build !noweb

package relayapi

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/webbridge"
)

type refusing struct {
	fixture
	err *error
}

func (r refusing) Send(_ context.Context, m webbridge.Send) error {
	if errors.Is(*r.err, webbridge.ErrConfirm) && m.Confirmed {
		return nil
	}
	return *r.err
}

func TestRelayRefusalReasons(t *testing.T) {
	var result error
	f := refusing{fixture{webbridge.NewFeed(), make(chan webbridge.Send, 1)}, &result}
	defer f.Close()
	f.publish(4)
	s, err := Start(config(), f)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	c, err := Connect(t.Context(), relay.Config{URL: s.URL, Password: password})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	events := make(chan relay.Event, 1)
	go c.Run(events)
	select {
	case <-events:
	case <-time.After(4 * time.Second):
		t.Fatal("no state")
	}
	result = webbridge.ErrDelivery
	if err := c.Input(4, "hello"); !errors.Is(err, ErrUncertain) {
		t.Fatal(err)
	}
	result = errors.New("backend detail")
	if err := c.Input(4, "hello"); !errors.Is(err, ErrUncertain) {
		t.Fatal(err)
	}
	result = webbridge.ErrTarget
	if err := c.Input(4, "hello"); err == nil || errors.Is(err, ErrUncertain) {
		t.Fatal(err)
	}
	result = webbridge.ErrConfirm
	if err := c.Input(4, "hello"); !errors.Is(err, webbridge.ErrConfirm) {
		t.Fatal(err)
	}
	if _, err := c.InputConfirmed(4, "hello"); err != nil {
		t.Fatal(err)
	}
}

func TestWriteTimeGrowsWithSize(t *testing.T) {
	s := &Server{writeRate: 128 << 10}
	if got := time.Until(s.writeTime(maxState)); got < 60*time.Second || got > 70*time.Second {
		t.Fatal(got)
	}
}
