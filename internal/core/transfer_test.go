package core

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestThrottle(t *testing.T) {
	th := Throttle{Every: time.Second}
	now := time.Unix(100, 0)
	if !th.Allow(now, false) || th.Allow(now.Add(time.Millisecond), false) || !th.Allow(now.Add(time.Millisecond), true) || !th.Allow(now.Add(2*time.Second), false) {
		t.Fatal("throttle")
	}
}

func TestPasteStopsWhenDestinationGoes(t *testing.T) {
	post := func(f func()) { f() }
	var sent []string
	open := true
	err := Paste(context.Background(), post, time.Millisecond, []string{"a", "b", "c"}, func() bool { return open }, func(s string) (bool, error) {
		sent = append(sent, s)
		open = false
		return false, nil
	}, nil)
	if !errors.Is(err, ErrDestinationGone) || len(sent) != 1 {
		t.Fatalf("%v %v", err, sent)
	}
}

func TestPasteReportsEcho(t *testing.T) {
	var echoes []bool
	err := Paste(context.Background(), func(f func()) { f() }, time.Millisecond, []string{"a", "b"}, func() bool { return true }, func(s string) (bool, error) { return s == "b", nil }, func(n int, _ string, e bool) { echoes = append(echoes, e) })
	if err != nil || len(echoes) != 2 || echoes[0] || !echoes[1] {
		t.Fatalf("%v %v", err, echoes)
	}
}

func TestOnUICancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := OnUI(ctx, func(func()) {}, func() bool { return true }); err == nil {
		t.Fatal("expected cancellation")
	}
}
