package core

import "strings"

// FindName returns the indexes of the names equal to want. An exact match wins.
// Without one, letter case and repeated spaces don't count.
func FindName(names []string, want string) []int {
	want = strings.Join(strings.Fields(want), " ")
	var exact, folded []int
	for i, name := range names {
		name = strings.Join(strings.Fields(name), " ")
		if name == want {
			exact = append(exact, i)
		} else if strings.EqualFold(name, want) {
			folded = append(folded, i)
		}
	}
	if len(exact) > 0 {
		return exact
	}
	return folded
}
