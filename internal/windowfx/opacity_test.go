package windowfx

import (
	"fyne.io/fyne/v2/test"
	"math"
	"testing"
)

func TestOpacityBoundsAndUnsupportedDisplay(t *testing.T) {
	for _, tc := range []struct{ in, out float64 }{{0, .4}, {.75, .75}, {2, 1}, {math.NaN(), 1}, {math.Inf(1), 1}} {
		if Clamp(tc.in) != tc.out {
			t.Fatal(tc)
		}
	}
	a := test.NewApp()
	defer a.Quit()
	w := a.NewWindow("test")
	defer w.Close()
	if Supported(w) || Apply(w, .8) != ErrUnsupported {
		t.Fatal("headless display incorrectly accepted opacity")
	}
}
