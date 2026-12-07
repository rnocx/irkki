package core

import (
	"testing"
	"time"
)

func TestDayChanged(t *testing.T) {
	loc := time.Local
	a := time.Date(2026, 11, 10, 23, 59, 0, 0, loc)
	b := time.Date(2026, 11, 11, 0, 1, 0, 0, loc)
	if !DayChanged(a, b) || DayChanged(b, b.Add(time.Hour)) || DayChanged(time.Time{}, b) {
		t.Fatal("day change detection wrong")
	}
	if got := DayLabel(b); got != "Day changed to Wednesday, 11 November 2026" {
		t.Fatal(got)
	}
}
