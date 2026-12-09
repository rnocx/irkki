package otr

import (
	"strings"
	"testing"
	"time"
)

func TestJoinerRebuildsSplitFrames(t *testing.T) {
	var j Joiner
	now := time.Now()
	frag := "?OTR|1A2B3C4D|5E6F7A8B,00001,00002,AAMDxxxxxxxxxxxxxxxxxxxxxx,"
	// A fragment cut in the middle of its piece.
	if got, wait := j.Join("bob", frag[:40], now); !wait || got != "" {
		t.Fatalf("head not held: %q %v", got, wait)
	}
	got, wait := j.Join("Bob", frag[40:], now.Add(time.Second))
	if wait || got != frag {
		t.Fatalf("not rejoined: %q %v", got, wait)
	}
	// An encoded message split in three.
	msg := "?OTR:AAMD" + strings.Repeat("QUJD", 30) + "."
	j.Join("bob", msg[:50], now)
	if _, wait := j.Join("bob", msg[50:100], now); !wait {
		t.Fatal("middle piece should still be held")
	}
	if got, wait := j.Join("bob", msg[100:], now); wait || got != msg {
		t.Fatalf("three pieces not rejoined: %q", got)
	}
}

func TestJoinerLeavesOtherLinesAlone(t *testing.T) {
	var j Joiner
	now := time.Now()
	for _, line := range []string{"?OTRv3?", "hello there", "?OTR:AAMDabc.", "?OTR|1|2,00001,00001,abc,", "?OTR Error: x"} {
		if got, wait := j.Join("bob", line, now); wait || got != line {
			t.Fatalf("%q was changed: %q %v", line, got, wait)
		}
	}
	// A held head that is followed by ordinary chat, or goes stale, is dropped.
	j.Join("bob", "?OTR:AAMDabc", now)
	if got, wait := j.Join("bob", "hi, how are you", now); wait || got != "hi, how are you" {
		t.Fatalf("chat after a head was swallowed: %q", got)
	}
	j.Join("bob", "?OTR:AAMDabc", now)
	if got, wait := j.Join("bob", "QUJD.", now.Add(time.Minute)); wait || got != "QUJD." {
		t.Fatalf("stale head was joined: %q", got)
	}
	// Another sender's line never joins.
	j.Join("bob", "?OTR:AAMDabc", now)
	if got, wait := j.Join("carol", "QUJD.", now); wait || got != "QUJD." {
		t.Fatalf("joined across senders: %q", got)
	}
}
