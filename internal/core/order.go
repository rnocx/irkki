package core

import "sort"

// MoveTo returns names with name moved so it ends at the 1-based position pos,
// shifting the others (insertion, not swapping). The first `pinned` entries
// (the desktop frontend pins "Server") never move and cannot be displaced.
// An unknown or pinned name returns an unchanged copy.
func MoveTo(names []string, name string, pos, pinned int, same func(a, b string) bool) []string {
	out := append([]string(nil), names...)
	from := -1
	for i, n := range out {
		if same(n, name) {
			from = i
			break
		}
	}
	if from < pinned || from < 0 {
		return out
	}
	pos = max(pinned+1, min(len(out), pos))
	item := out[from]
	rest := append(append([]string(nil), out[:from]...), out[from+1:]...)
	to := pos - 1
	out = append(rest[:to:to], append([]string{item}, rest[to:]...)...)
	return out
}

// ApplyOrder sorts names by their position in the saved order. Names not in the
// saved order keep their relative order after all saved ones.
func ApplyOrder(names, saved []string, fold func(string) string) []string {
	rank := map[string]int{}
	for i, n := range saved {
		if _, ok := rank[fold(n)]; !ok {
			rank[fold(n)] = i
		}
	}
	key := func(n string) int {
		if r, ok := rank[fold(n)]; ok {
			return r
		}
		return len(saved)
	}
	out := append([]string(nil), names...)
	sort.SliceStable(out, func(i, j int) bool { return key(out[i]) < key(out[j]) })
	return out
}
