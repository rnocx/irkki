package core

import (
	"reflect"
	"strings"
	"testing"
)

func same(a, b string) bool { return strings.EqualFold(a, b) }

func TestMoveTo(t *testing.T) {
	names := []string{"Server", "#a", "#b", "#c", "#d"}
	for _, tc := range []struct {
		name   string
		pos    int
		pinned int
		want   []string
	}{
		{"#d", 2, 1, []string{"Server", "#d", "#a", "#b", "#c"}},
		{"#a", 4, 1, []string{"Server", "#b", "#c", "#a", "#d"}},
		{"#b", 99, 1, []string{"Server", "#a", "#c", "#d", "#b"}},
		{"#c", 1, 1, []string{"Server", "#c", "#a", "#b", "#d"}}, // cannot displace pinned Server
		{"Server", 3, 1, names},                                  // pinned never moves
		{"#C", 1, 0, []string{"#c", "Server", "#a", "#b", "#d"}}, // case-insensitive, nothing pinned
		{"#zzz", 2, 1, names},
	} {
		if got := MoveTo(names, tc.name, tc.pos, tc.pinned, same); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s->%d: %v want %v", tc.name, tc.pos, got, tc.want)
		}
	}
	if names[1] != "#a" {
		t.Fatal("input modified")
	}
}

func TestApplyOrder(t *testing.T) {
	got := ApplyOrder([]string{"Server", "#x", "#b", "#a", "#y"}, []string{"#A", "#b", "Server"}, strings.ToLower)
	want := []string{"#a", "#b", "Server", "#x", "#y"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v want %v", got, want)
	}
	if got := ApplyOrder([]string{"b", "a"}, nil, strings.ToLower); !reflect.DeepEqual(got, []string{"b", "a"}) {
		t.Fatalf("no saved order must keep order: %v", got)
	}
}
