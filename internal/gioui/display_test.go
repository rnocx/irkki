package gioui

import (
	"errors"
	"testing"
	"time"
)

func fakeWait(counts []int) (displayWait, *int, *[]string, *time.Time) {
	i, wakes := 0, 0
	var logs []string
	clock := time.Unix(0, 0)
	d := displayWait{
		active: func() int {
			n := counts[min(i, len(counts)-1)]
			i++
			return n
		},
		wake:     func() { wakes++ },
		timeout:  5 * time.Second,
		interval: time.Second,
		logf:     func(f string, a ...any) { logs = append(logs, f) },
		sleep:    func(dur time.Duration) { clock = clock.Add(dur) },
		now:      func() time.Time { return clock },
	}
	return d, &wakes, &logs, &clock
}

func TestWaitForDisplayReadyDoesNothing(t *testing.T) {
	d, wakes, logs, _ := fakeWait([]int{1})
	if err := d.waitForDisplay(); err != nil || *wakes != 0 || len(*logs) != 0 {
		t.Fatalf("err=%v wakes=%d logs=%v", err, *wakes, *logs)
	}
}

func TestWaitForDisplayWakesThenProceeds(t *testing.T) {
	d, wakes, logs, _ := fakeWait([]int{0, 0, 0, 1})
	if err := d.waitForDisplay(); err != nil {
		t.Fatal(err)
	}
	if *wakes != 3 || len(*logs) != 2 {
		t.Fatalf("wakes=%d logs=%v", *wakes, *logs)
	}
}

func TestWaitForDisplayTimesOutWithAnError(t *testing.T) {
	d, _, _, clock := fakeWait([]int{0})
	err := d.waitForDisplay()
	if !errors.Is(err, errNoDisplay) {
		t.Fatalf("err = %v", err)
	}
	if clock.Unix() != 5 {
		t.Fatalf("waited %ds, want 5", clock.Unix())
	}
}
