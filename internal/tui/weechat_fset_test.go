package tui

import (
	"strings"
	"testing"
)

func TestFSetMachineFormatAndParsing(t *testing.T) {
	if got := fsetMachineFormat(); got != fsetMarker+strings.Join([]string{"${__name}", "${__type_en}", "${__value}", "${__default_value}", "${__parent_value}", "${value_changed}", "${value_undef}", "${__min}", "${__max}", "${__string_values}", "${__description}"}, fsetSeparator) {
		t.Fatalf("unexpected machine format: %q", got)
	}
	line := "-- " + fsetMarker + "irc.look.color_nicks" + fsetSeparator + "boolean" + fsetSeparator + "on" + fsetSeparator + "off" + fsetSeparator + fsetSeparator + "1" + fsetSeparator + "0" + fsetSeparator + fsetSeparator + fsetSeparator + fsetSeparator + "use nick colors"
	o, ok := parseFSetLine(line)
	if !ok || o.Name != "irc.look.color_nicks" || o.Type != "boolean" || o.Value != "on" || o.Default != "off" || !o.Changed {
		t.Fatalf("machine line parse: %#v %t", o, ok)
	}
}

func TestFSetFallbackAndArguments(t *testing.T) {
	o, ok := parseFSetLine("* irc.look.nick_prefix string \"<\"")
	if !ok || o.Name != "irc.look.nick_prefix" || o.Value != "<" {
		t.Fatalf("fallback parse: %#v %t", o, ok)
	}
	if got := fsetSettingCommand(o, "hello world"); got != `/set irc.look.nick_prefix "hello world"` {
		t.Fatal(got)
	}
	if got := toggleValueForFSet("on"); got != "off" || toggleValueForFSet("text") != "" {
		t.Fatal("boolean toggle")
	}
}

func TestTruncateFSetKeepsRowsSingleLine(t *testing.T) {
	if got := truncateFSet("abcdef", 5); got != "abcd…" {
		t.Fatalf("truncate: %q", got)
	}
	if got := truncateFSet("hej 👋 världen", 7); len([]rune(got)) != 7 {
		t.Fatalf("rune width: %q", got)
	}
	if got := truncateFSet("short", 20); got != "short" {
		t.Fatalf("unchanged: %q", got)
	}
}

func toggleValueForFSet(value string) string {
	switch value {
	case "on":
		return "off"
	case "off":
		return "on"
	default:
		return ""
	}
}
