package ui

import (
	"fmt"
	"fyne.io/fyne/v2/test"
	"os"
	"runtime"
	"runtime/pprof"
	"testing"
	"time"
)

// Opt-in, synthetic busy-buffer profile. Never connects or reads user profiles.
func TestBusyBufferSwitchProfile(t *testing.T) {
	if os.Getenv("IRKKI_PROFILE_SWITCH") == "" {
		t.Skip("set IRKKI_PROFILE_SWITCH to collect a switch profile")
	}
	a := test.NewApp()
	defer a.Quit()
	s := newWorkspace(a)
	s.w.Show()
	defer s.w.Close()
	v := s.networks[0].view
	v.ready = true
	v.profile = connectionProfile{ID: "synthetic", Name: "Local"}
	v.nick = "me"
	for _, name := range []string{"#one", "#two"} {
		v.ensureBuffer(name, false)
		for i := 0; i < 500; i++ {
			body := fmt.Sprintf("Message %d in %s: a compact IRC message with enough text to wrap when the window is narrow.", i, name)
			if i%10 == 0 {
				body = "\x0304colored\x0f " + body
			}
			v.history[name] = append(v.history[name], chatLine{ID: uint64(i + 1), Author: []string{"alice", "bob", "carol"}[i%3], Text: body, At: time.Date(2026, 11, 10, 12, i/60, i%60, 0, time.UTC)})
		}
	}
	profile, err := os.Create(os.Getenv("IRKKI_PROFILE_SWITCH"))
	if err != nil {
		t.Fatal(err)
	}
	defer profile.Close()
	if err := pprof.StartCPUProfile(profile); err != nil {
		t.Fatal(err)
	}
	defer pprof.StopCPUProfile()
	for _, name := range []string{"#one", "#two", "#one"} {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		started := time.Now()
		v.selectBuffer(name)
		elapsed := time.Since(started)
		runtime.ReadMemStats(&after)
		t.Logf("switch %s: %s, allocated %.1f MiB", name, elapsed, float64(after.TotalAlloc-before.TotalAlloc)/(1<<20))
	}
}
