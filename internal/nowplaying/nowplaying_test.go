package nowplaying

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestMetadataDecoding(t *testing.T) {
	for _, tc := range []struct {
		data, title string
		playing     bool
	}{
		{`{"title":"A \"song\"","artist":"Björk","album":"Debut","player":"Music","playing":true}`, `A "song"`, true},
		{"\ufeff{\"title\":\"Paused\",\"playing\":false}\n", "Paused", false},
		{"null", "", false},
		{`{"artist":"Missing title"}`, "", false},
	} {
		track, err := decode([]byte(tc.data))
		if err != nil {
			t.Fatal(err)
		}
		track = normalize(track)
		if tc.title == "" {
			if track != nil {
				t.Fatalf("expected no item, got %+v", track)
			}
		} else if track == nil || track.Title != tc.title || track.Playing != tc.playing {
			t.Fatalf("got %+v", track)
		}
	}
	for _, data := range []string{"", "garbage", `{"title":5}`, `[]`} {
		if _, err := decode([]byte(data)); err == nil {
			t.Errorf("accepted %q", data)
		}
	}
}

func TestMetadataCannotInjectLinesOrIRCFormatting(t *testing.T) {
	track := normalize(&Track{Title: "\x01ACTION\x01\n\x02Title\x0f\r\x00", Artist: strings.Repeat("🎵", 100), Album: strings.Repeat("a", 100), Player: "Some\tplayer"})
	if track.Title != "ACTION Title" || track.Player != "Some player" {
		t.Fatalf("%+v", track)
	}
	if len(track.Artist) > 120 || !utf8.ValidString(track.Artist) || len(track.Album) > 80 {
		t.Fatalf("unbounded metadata: %+v", track)
	}
	if !strings.HasSuffix(track.Artist, "…") {
		t.Fatal("missing truncation marker")
	}
}

func TestCancelledQuery(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Read(ctx); err == nil {
		t.Fatal("cancelled query succeeded")
	}
}
