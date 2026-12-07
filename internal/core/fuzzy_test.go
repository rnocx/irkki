package core

import (
	"reflect"
	"testing"
)

func TestFuzzyMatchAndRank(t *testing.T) {
	short, ok := FuzzyMatch("dev", "#dev")
	long, _ := FuzzyMatch("dev", "#development")
	if !ok || short <= long {
		t.Fatal("shorter candidate should rank higher")
	}
	if _, ok := FuzzyMatch("ved", "#dev"); ok {
		t.Fatal("out-of-order match")
	}
	if _, ok := FuzzyMatch("", "anything"); !ok {
		t.Fatal("empty query matches")
	}
	items := []string{"Libera / #development", "Libera / #random", "OFTC / #dev", "Libera / #devops"}
	if got := RankFuzzy("dev", items); !reflect.DeepEqual(got, []int{2, 3, 0}) {
		t.Fatalf("%v", got)
	}
	if got := RankFuzzy("", items); !reflect.DeepEqual(got, []int{0, 1, 2, 3}) {
		t.Fatalf("empty query must keep order: %v", got)
	}
}
