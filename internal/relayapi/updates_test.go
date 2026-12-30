package relayapi

import (
	"encoding/json"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestDeltaWindows(t *testing.T) {
	a := Buffer{ID: 1, Name: "#a", Target: 5, ReadTarget: 6}
	for i := range 100 {
		a.Lines = append(a.Lines, Line{Text: "retained-" + strconv.Itoa(i)})
	}
	b := Buffer{ID: 2, Name: "#b", Members: []Member{{Nick: "unrelated"}}}
	prev := State{Epoch: "scope", Revision: 7, Buffers: []Buffer{a, b}}
	shifted := a
	shifted.ReadTarget = 7
	shifted.Lines = append(slices.Clone(a.Lines[1:]), Line{Text: "latest"})
	diff := changes(prev, State{Buffers: []Buffer{shifted, b}})
	data, _ := json.Marshal(diff)
	if strings.Contains(string(data), "unrelated") || strings.Contains(string(data), "retained") || len(diff.Lines) != 1 || diff.Lines[0].Drop != 1 || len(diff.Lines[0].Append) != 1 {
		t.Fatal(string(data))
	}
	t.Logf("one new line, %d bytes in delta", len(data))
	edited := a
	edited.ReadTarget = 0
	edited.Lines = slices.Clone(a.Lines)
	edited.Lines[10].Unread = true
	rebound := b
	rebound.Target = 99
	for _, buffers := range [][]Buffer{{shifted, b}, {a, b}, {b, a}, {b}, {edited, rebound}, {a, b, {ID: 3, Name: "#a"}}, {}} {
		next := State{Epoch: "scope", Revision: 11, Buffers: buffers}
		data, err := json.Marshal(changes(prev, next))
		if err != nil {
			t.Fatal(err)
		}
		var wire delta
		if err = json.Unmarshal(data, &wire); err != nil {
			t.Fatal(err)
		}
		got, err := wire.apply(prev, 11)
		if err != nil || !reflect.DeepEqual(got, next) {
			t.Fatalf("bad update: %v %s", err, data)
		}
	}
	for _, bad := range []delta{{Base: 6}, {Base: 7, Order: []uint64{1, 1}}, {Base: 7, Lines: []lineEdit{{ID: 1, Drop: 101}}}, {Base: 7, Lines: []lineEdit{{ID: 9}}}} {
		if _, err := bad.apply(prev, 8); err == nil {
			t.Fatal("accepted malformed delta", bad)
		}
	}
}
