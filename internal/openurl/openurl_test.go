package openurl

import (
	"reflect"
	"testing"
)

func TestFindTrimsPunctuationAndRejectsOtherSchemes(t *testing.T) {
	got := Find("see https://example.com/a?b=1, and (http://x.org/p). ftp://nope file:///etc/passwd javascript:alert(1)")
	want := []string{"https://example.com/a?b=1", "http://x.org/p"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Find = %q, want %q", got, want)
	}
	if Open("file:///etc/passwd") == nil || Open("javascript:alert(1)") == nil {
		t.Error("Open accepted a non-web link")
	}
	if Short("https://example.com/", 40) != "example.com" || len([]rune(Short("https://example.com/"+string(make([]rune, 0))+"averyveryverylongpathname/that/goes/on", 20))) != 20 {
		t.Error("Short did not trim")
	}
}
