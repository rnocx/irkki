// Package nowplaying reads media metadata without controlling playback.
package nowplaying

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Track is a snapshot of a media session. Nil means there is no current item.
type Track struct {
	Title   string `json:"title"`
	Artist  string `json:"artist"`
	Album   string `json:"album"`
	Player  string `json:"player"`
	Playing bool   `json:"playing"`
}

// Read bounds the whole query, including any external helper or D-Bus calls.
func Read(ctx context.Context) (*Track, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	track, err := readPlatform(ctx)
	if ctx.Err() != nil {
		return nil, errors.New("media query timed out or was cancelled")
	}
	return normalize(track), err
}

func clean(s string, max int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > max {
		s = s[:max-3]
		for !utf8.ValidString(s) {
			s = s[:len(s)-1]
		}
		s = strings.TrimSpace(s) + "…"
	}
	return s
}

func normalize(track *Track) *Track {
	if track == nil {
		return nil
	}
	track.Title = clean(track.Title, 160)
	track.Artist = clean(track.Artist, 120)
	track.Album = clean(track.Album, 80)
	track.Player = clean(track.Player, 64)
	if track.Title == "" {
		return nil
	}
	return track
}

func decode(data []byte) (*Track, error) {
	var track *Track
	data = []byte(strings.TrimPrefix(strings.TrimSpace(string(data)), "\ufeff"))
	if err := json.Unmarshal(data, &track); err != nil {
		return nil, errors.New("media service returned invalid metadata")
	}
	return track, nil
}
