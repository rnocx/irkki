//go:build darwin || windows

package nowplaying

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMediaQueryHelper(t *testing.T) {
	if len(os.Args) < 3 || os.Args[len(os.Args)-2] != "--" {
		return
	}
	switch os.Args[len(os.Args)-1] {
	case "track":
		fmt.Print(`{"title":"A track","playing":true}`)
	case "large":
		fmt.Print(strings.Repeat("x", 40*1024))
	case "slow":
		time.Sleep(10 * time.Second)
	}
	os.Exit(0)
}

func TestMediaCommandLimits(t *testing.T) {
	// The race runtime normally sleeps for a second at process exit. Disable
	// that delay only in helper children so the query deadline tests real work.
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	for _, kind := range []string{"track", "large", "slow"} {
		t.Run(kind, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
			defer cancel()
			start := time.Now()
			track, err := queryCommand(ctx, os.Args[0], "-test.run=^TestMediaQueryHelper$", "--", kind)
			if kind == "track" {
				if err != nil || track == nil || track.Title != "A track" || !track.Playing {
					t.Fatalf("%+v %v", track, err)
				}
			} else if err == nil {
				t.Fatalf("%s query succeeded", kind)
			}
			if time.Since(start) > 3*time.Second {
				t.Fatal("query exceeded its deadline")
			}
		})
	}
}
