package irc

import (
	"testing"
	"time"
)

func TestLinkStatsWindow(t *testing.T) {
	c := &Client{}
	for i := 1; i <= 16; i++ {
		c.pings.add(PingSample{RTT: time.Duration(i) * time.Millisecond})
	}
	s := c.LinkStats()
	if len(s.Samples) != 12 || s.Samples[0].RTT != 5*time.Millisecond {
		t.Fatal(s)
	}
	c.pings.add(PingSample{Missed: true})
	if s.Samples[0].RTT != 5*time.Millisecond {
		t.Fatal("snapshot shares live history")
	}
}
