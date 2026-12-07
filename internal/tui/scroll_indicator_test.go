package tui

import "testing"

func TestScrollIndicatorStates(t *testing.T) {
	tests := []struct {
		held               bool
		unread, highlights int
		state              scrollIndicator
	}{
		{held: false, unread: 0, highlights: 0, state: scrollAtBottom},
		{held: true, unread: 0, highlights: 0, state: scrollAway},
		{held: true, unread: 2, highlights: 0, state: scrollUnread},
		{held: true, unread: 2, highlights: 1, state: scrollHighlight},
	}
	for _, tt := range tests {
		if got := scrollIndicatorFor(tt.held, tt.unread, tt.highlights); got != tt.state {
			t.Fatalf("scrollIndicatorFor(%t, %d, %d) = %d, want %d", tt.held, tt.unread, tt.highlights, got, tt.state)
		}
	}
}
