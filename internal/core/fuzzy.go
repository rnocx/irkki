package core

import (
	"sort"
	"strings"
)

// FuzzyMatch scores query as an in-order subsequence of candidate. Consecutive
// letters and word starts score higher; shorter candidates beat longer ones.
func FuzzyMatch(query, candidate string) (int, bool) {
	needle := []rune(strings.ToLower(strings.TrimSpace(query)))
	hay := []rune(strings.ToLower(candidate))
	if len(needle) == 0 {
		return 0, true
	}
	at, score, prev := 0, 0, -2
	for _, r := range needle {
		found := -1
		for at < len(hay) {
			i := at
			at++
			if hay[i] == r {
				found = i
				break
			}
		}
		if found < 0 {
			return 0, false
		}
		score += 10
		if found == prev+1 {
			score += 15
		}
		if found == 0 || strings.ContainsRune("#&-_ .", hay[max(0, found-1)]) {
			score += 20
		}
		prev = found
	}
	return score - len(hay), true
}

// RankFuzzy returns the indexes of the items matching query, best match first;
// equal scores (including every item for an empty query) keep their order.
func RankFuzzy(query string, items []string) []int {
	type scored struct{ index, score int }
	var hits []scored
	for i, item := range items {
		if score, ok := FuzzyMatch(query, item); ok {
			hits = append(hits, scored{i, score})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	out := make([]int, len(hits))
	for i, h := range hits {
		out[i] = h.index
	}
	return out
}
