package bench

import (
	"reflect"
	"strings"
	"testing"
)

func TestScenarioIsDeterministic(t *testing.T) {
	a, b := BacklogFor(3, 500), BacklogFor(3, 500)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("backlog differs between calls")
	}
	if reflect.DeepEqual(BacklogFor(3, 50), BacklogFor(4, 50)) {
		t.Fatal("channels share a backlog")
	}
	if !reflect.DeepEqual(FloodLines(1000), FloodLines(1000)) {
		t.Fatal("flood differs between calls")
	}
}

func TestScenarioMix(t *testing.T) {
	lines := BacklogFor(0, 10000)
	var long, urls, colour int
	for _, l := range lines {
		if len(l.Text) > 250 {
			long++
		}
		if strings.Contains(l.Text, "http") {
			urls++
		}
		if strings.Contains(l.Text, "\x03") {
			colour++
		}
		if strings.Contains(l.Text, OwnNick) {
			t.Fatal("scenario must never mention the bench nick")
		}
	}
	if long < 300 || long > 800 || urls < 200 || colour < 150 {
		t.Fatalf("mix off: long=%d urls=%d colour=%d", long, urls, colour)
	}
	if m := lines[0].Message(); m.Command != "PRIVMSG" || m.Tags["time"] == "" || m.Nick() == "" {
		t.Fatalf("bad message %+v", m)
	}
}
