package core

import (
	"slices"
	"testing"
)

func TestFindName(t *testing.T) {
	names := []string{"Libera", "libera", "Home  Relay", "OFTC", "OFTC"}
	for want, found := range map[string][]int{
		"Libera": {0}, "libera": {1}, "LIBERA": {0, 1}, "home relay": {2}, "OFTC": {3, 4}, "lib": nil, "": nil,
	} {
		if got := FindName(names, want); !slices.Equal(got, found) {
			t.Errorf("%q -> %v, want %v", want, got, found)
		}
	}
}
