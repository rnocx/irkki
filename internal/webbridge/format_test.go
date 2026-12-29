package webbridge

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDisplayLine(t *testing.T) {
	l := Line{Text: "<\x0304小猫\x0f> a\x02b\x1dc\x1f\x1ed\x0fe", Highlight: true}
	data, err := json.Marshal(l)
	if err != nil {
		t.Fatal(err)
	}
	var got displayLine
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.Nick != "小猫" || got.Text != "<小猫> abcde" || !got.Highlight || got.Art || len(got.Runs) != 5 {
		t.Fatalf("unexpected display line %s", data)
	}
	if !got.Runs[1].Bold || got.Runs[1].Italic || !got.Runs[2].Italic || !got.Runs[3].Underline || !got.Runs[3].Strike || got.Runs[4] != (run{Text: "e"}) {
		t.Fatalf("bad style transitions %s", data)
	}
}

func TestWebArt(t *testing.T) {
	for _, tc := range []struct {
		raw    string
		art    bool
		fg, bg string
	}{
		{"\x0304,04   ", true, "#ff0000", "#ff0000"},
		{"\x04ffffff,112233▀▄░▒", true, "#ffffff", "#112233"},
		{"\x16   ", true, "#1e1e2e", "#cdd6f4"},
		{"\x0304,01loading ███", false, "#f37799", "#45475a"},
		{"\x1b[38;2;255;170;0mhello", false, "#ffaa00", ""},
	} {
		got := Line{Text: "<ann> " + tc.raw}.display()
		if got.Art != tc.art || len(got.Runs) != 1 || got.Runs[0].FG != tc.fg || got.Runs[0].BG != tc.bg {
			t.Errorf("%q: %+v", tc.raw, got)
		}
	}
	got := Line{Text: "<ann> \x0304,04important"}.display()
	if got.Runs[0].ArtFG != "#ff0000" || got.Runs[0].ArtBG != "#ff0000" {
		t.Fatalf("art caption lost original colours: %+v", got.Runs[0])
	}
	if got.Runs[0].FG == got.Runs[0].BG {
		t.Error("invisible prose")
	}
}

func TestWebTextOnly(t *testing.T) {
	for _, raw := range []string{"<ann> ", "<ann> \x02", "<ann> \x1b]8;;secret\x07<img src=x>\x1b]8;;\x07"} {
		data, err := json.Marshal(Line{Text: raw})
		if err != nil || strings.Contains(string(data), "<") || strings.Contains(string(data), "secret") || strings.Contains(string(data), "\\u001b") {
			t.Fatalf("%s: %v", data, err)
		}
	}
}
