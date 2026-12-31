package webbridge

import "testing"

func TestRelayNames(t *testing.T) {
	for name, want := range map[string]bool{
		"ann|away": true, "ann`": true, `ann\o`: true, "[bot]": true,
		"ann bob": false, "ann;quit": false, "a,b": false, "$nick": false, "-server": false, "a\nb": false,
	} {
		m := Action{Kind: "whois", Network: 1, Buffer: 2, Target: 3, Name: name}
		if m.Valid() != want {
			t.Errorf("nick %q: valid = %v", name, !want)
		}
	}
	for name, want := range map[string]bool{
		"##linux": true, "#foo/bar": true, "#café": true, "#日本": true, "#c#": true,
		"#a b": false, "#a,#b": false, "#a:b": false, "#a;b": false, "#$x": false, `#a\b`: false,
		"#a\u202eb": false, "#": false, "linux": false,
	} {
		if ValidChannel(name) != want {
			t.Errorf("channel %q: valid = %v", name, !want)
		}
	}
	if CommandSafe(`ann\o`) || !CommandSafe("ann|away") {
		t.Fatal("wrong WeeChat command characters")
	}
}
