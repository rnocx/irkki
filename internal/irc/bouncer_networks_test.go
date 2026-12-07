package irc

import "testing"

func TestEncodeBouncerAttrsEscapesAndSorts(t *testing.T) {
	got := encodeBouncerAttrs(map[string]string{"name": "Libera Chat", "pass": `a;b\\c`})
	if got != `name=Libera\sChat;pass=a\:b\\\\c` {
		t.Fatalf("encoded attrs = %q", got)
	}
}

func TestBouncerNetworkAttrsRequiresAddress(t *testing.T) {
	if _, err := bouncerNetworkAttrs(BouncerNetwork{Name: "Libera"}, false); err == nil {
		t.Fatal("missing address accepted")
	}
	if !validBouncerNetworkID("42") || validBouncerNetworkID("0") || validBouncerNetworkID("name") {
		t.Fatal("network ID validation is incorrect")
	}
}
