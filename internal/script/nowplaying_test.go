package script

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/nowplaying"
)

func TestNowPlayingPermission(t *testing.T) {
	m, _, _ := withHost(t, map[string]string{"p.lua": `irkki.nowplaying(function() end)`})
	if err := m.Load("p"); err == nil || !strings.Contains(err.Error(), `needs the "media" permission`) {
		t.Fatalf("%v", err)
	}
}

func TestNowPlayingUnloadCancelsQuery(t *testing.T) {
	m, h, k := withHost(t, map[string]string{"p.lua": header(`"media"`, "") + `
irkki.command("/probe", {}, function()
  irkki.nowplaying(function() irkki.notify("late callback") end)
  assert(not pcall(irkki.nowplaying, function() end))
end)`})
	approve(t, m, "p")
	loadAll(t, m, "p")
	s := m.Scripts()[0]
	done := make(chan struct{})
	s.collectMedia = func(ctx context.Context) (*nowplaying.Track, error) {
		defer close(done)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if err := m.RunCommand("/probe", "", CommandContext{}); err != nil {
		t.Fatal(err)
	}
	m.Unload("p")
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("query was not cancelled")
	}
	for i := 0; i < 100 && s.mediaBusy.Load(); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.notes) != 0 || k.all() != "" {
		t.Fatalf("late callback or error: %v %s", h.notes, k.all())
	}
}

func TestOfficialNowPlayingScript(t *testing.T) {
	code, err := os.ReadFile(filepath.Join(officialScripts(t), "nowplaying.lua"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, args, buffer string
		track              *nowplaying.Track
		err                error
		want               string
		send               bool
	}{
		{"share", "", "#original", &nowplaying.Track{Title: "Title", Artist: "Artist", Album: "Album", Playing: true}, nil, "Now playing: Artist — Title [Album]", true},
		{"preview", " SHOW ", "#original", &nowplaying.Track{Title: "Title", Playing: true}, nil, "Now playing: Title", false},
		{"paused preview", "show", "#original", &nowplaying.Track{Title: "Title"}, nil, "Paused: Title", false},
		{"paused share", "", "#original", &nowplaying.Track{Title: "Title"}, nil, "Nothing is currently playing.", false},
		{"no session", "", "#original", nil, nil, "Nothing is currently playing.", false},
		{"error", "show", "#original", nil, errors.New("service unavailable"), "nowplaying: service unavailable", false},
		{"usage", "bad", "#original", nil, nil, "Usage: /np [show]", false},
		{"server", "", "Server", nil, nil, "Select a channel or query to send it to, or use /np show", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, h, k := withHost(t, map[string]string{"nowplaying.lua": string(code)})
			approve(t, m, "nowplaying")
			loadAll(t, m, "nowplaying")
			s := m.Scripts()[0]
			s.collectMedia = func(context.Context) (*nowplaying.Track, error) { return tc.track, tc.err }
			if err := m.RunCommand("/np", tc.args, CommandContext{Network: "libera", Buffer: tc.buffer}); err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 300 && s.mediaBusy.Load(); i++ {
				time.Sleep(10 * time.Millisecond)
			}
			h.mu.Lock()
			defer h.mu.Unlock()
			if tc.send {
				if len(h.sends) != 1 || h.sends[0].name != "#original" || h.sends[0].network != "libera" || h.sends[0].text != tc.want || len(h.prints) != 0 {
					t.Fatalf("sends %v prints %v", h.sends, h.prints)
				}
			} else if len(h.sends) != 0 || len(h.prints) != 1 || h.prints[0] != tc.want {
				t.Fatalf("sends %v prints %v", h.sends, h.prints)
			}
			if k.all() != "" {
				t.Fatal(k.all())
			}
		})
	}
}

func TestNowPlayingPendingAndRecovery(t *testing.T) {
	code, err := os.ReadFile(filepath.Join(officialScripts(t), "nowplaying.lua"))
	if err != nil {
		t.Fatal(err)
	}
	m, h, k := withHost(t, map[string]string{"nowplaying.lua": string(code)})
	approve(t, m, "nowplaying")
	loadAll(t, m, "nowplaying")
	s := m.Scripts()[0]
	release := make(chan struct{})
	s.collectMedia = func(context.Context) (*nowplaying.Track, error) { <-release; return nil, errors.New("unavailable") }
	c := CommandContext{Network: "libera", Buffer: "#go"}
	m.RunCommand("/np", "", c)
	m.RunCommand("/np", "", c)
	close(release)
	for i := 0; i < 300 && s.mediaBusy.Load(); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	s.collectMedia = func(context.Context) (*nowplaying.Track, error) {
		return &nowplaying.Track{Title: "Recovered", Playing: true}, nil
	}
	m.RunCommand("/np", "", c)
	for i := 0; i < 300 && s.mediaBusy.Load(); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.prints) != 2 || h.prints[0] != "nowplaying: query is already in progress" || h.prints[1] != "nowplaying: unavailable" || len(h.sends) != 1 || h.sends[0].text != "Now playing: Recovered" {
		t.Fatalf("sends %v prints %v", h.sends, h.prints)
	}
	if k.all() != "" {
		t.Fatal(k.all())
	}
}
