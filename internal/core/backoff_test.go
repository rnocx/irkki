package core

import (
	"errors"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
	"testing"
	"time"
)

func TestReconnectDelay(t *testing.T) {
	for attempt, want := range map[int]time.Duration{-3: time.Second, 0: time.Second, 1: 2 * time.Second, 5: 32 * time.Second, 100: 32 * time.Second} {
		if got := ReconnectDelay(attempt); got != want {
			t.Fatalf("attempt %d = %v, want %v", attempt, got, want)
		}
	}
}

func TestReconnectorDecisions(t *testing.T) {
	var r Reconnector
	if d, _ := r.Next(&irc.AuthError{Reason: "bad"}, true); d != ReconnectDenied || r.Attempts != 0 {
		t.Fatal("auth must not retry")
	}
	if d, _ := r.Next(&relay.AuthError{Reason: "bad"}, true); d != ReconnectDenied {
		t.Fatal("relay auth must not retry")
	}
	if d, _ := r.Next(errors.New("x"), false); d != ReconnectOff || r.Attempts != 0 {
		t.Fatal("disabled")
	}
	d, delay := r.Next(errors.New("x"), true)
	d2, delay2 := r.Next(errors.New("x"), true)
	if d != ReconnectRetry || delay != time.Second || d2 != ReconnectRetry || delay2 != 2*time.Second || r.Attempts != 2 {
		t.Fatal("retry schedule")
	}
	r.Reset()
	if r.Attempts != 0 {
		t.Fatal("reset")
	}
}
