//go:build cgo && !ci

package gioui

import "gioui.org/unit"

// The smallest window the layout is made for, in dp at the default text size.
const (
	minWindowWidth  = 640
	minWindowHeight = 400
)

// minWindow is the smallest window for a text size. Larger text needs a larger
// window to keep the panels and dialogs usable; smaller text does not shrink
// the minimum.
func minWindow(size int) (w, h unit.Dp) {
	s := unit.Dp(max(1, float32(clampTextSize(size))/defaultTextSize))
	return minWindowWidth * s, minWindowHeight * s
}

// The [desktop] font_size setting scales the whole interface. Sizes in this
// package are written for defaultTextSize; frame multiplies the window's
// metric by size/defaultTextSize, so text, spacing, icons and panel widths
// grow and shrink together and no widget needs to know the setting. A dp in
// this package is therefore a dp at the default size, which is also what the
// saved panel widths are in.
const (
	defaultTextSize = 14
	minTextSize     = 10
	maxTextSize     = 24
)

// clampTextSize keeps a configured size in range; zero or less means unset.
func clampTextSize(n int) int {
	if n <= 0 {
		return defaultTextSize
	}
	return min(max(n, minTextSize), maxTextSize)
}

// scaleMetric applies the interface scale of a text size to the metric of the
// display.
func scaleMetric(m unit.Metric, size int) unit.Metric {
	s := float32(clampTextSize(size)) / defaultTextSize
	// A zero field means 1, as in unit.Metric.
	if m.PxPerDp == 0 {
		m.PxPerDp = 1
	}
	if m.PxPerSp == 0 {
		m.PxPerSp = 1
	}
	m.PxPerDp *= s
	m.PxPerSp *= s
	return m
}
