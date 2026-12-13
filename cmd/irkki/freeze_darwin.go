package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime/pprof"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"

	"fyne.io/fyne/v2"
	"github.com/rnocx/irkki/internal/core"
	irkkiVersion "github.com/rnocx/irkki/internal/version"
	"golang.org/x/sys/unix"
)

const (
	freezeCheckInterval = 2 * time.Second
	freezeTimeout       = 10 * time.Second
)

func startFreezeDiagnostics(a fyne.App) func() {
	configPath, err := core.ConfigPath()
	if err != nil {
		log.Printf("Freeze diagnostics: %v", err)
		return func() {}
	}
	path := filepath.Join(filepath.Dir(configPath), "freeze.log")
	ctx, cancel := context.WithCancel(context.Background())
	requests := make(chan os.Signal, 1)
	signal.Notify(requests, syscall.SIGUSR1)
	a.Lifecycle().SetOnStarted(func() {
		var heartbeat atomic.Int64
		heartbeat.Store(time.Now().UnixNano())
		// The desktop driver ticks animations on the UI thread after polling
		// native events. This callback neither redraws nor queues UI work.
		pulse := fyne.NewAnimation(time.Second, func(float32) {
			heartbeat.Store(time.Now().UnixNano())
		})
		pulse.RepeatCount = fyne.AnimationRepeatForever
		pulse.Start()
		go watchForFreeze(ctx, path, &heartbeat, requests)
	})
	return func() {
		signal.Stop(requests)
		cancel()
	}
}

type freezeWatch struct {
	lastCheck    time.Time
	lastBeat     int64
	stalledSince time.Time
	reported     bool
}

func (w *freezeWatch) stalled(now time.Time, beat int64) bool {
	if beat != w.lastBeat {
		w.lastBeat = beat
		w.stalledSince = now
		w.reported = false
	}
	// Sleep or a scheduling gap can delay both the UI and the watchdog.
	// Allow a fresh observation window when execution resumes.
	gap := now.Round(0).Sub(w.lastCheck.Round(0))
	if gap < 0 || gap > 2*freezeCheckInterval {
		w.stalledSince = now
	}
	w.lastCheck = now
	if w.reported || now.Sub(w.stalledSince) < freezeTimeout {
		return false
	}
	w.reported = true
	return true
}

func watchForFreeze(ctx context.Context, path string, heartbeat *atomic.Int64, requests <-chan os.Signal) {
	ticker := time.NewTicker(freezeCheckInterval)
	defer ticker.Stop()
	var watch freezeWatch
	for {
		var reason string
		select {
		case <-ctx.Done():
			return
		case <-requests:
			reason = "manual capture (SIGUSR1)"
		case <-ticker.C:
			if !watch.stalled(time.Now(), heartbeat.Load()) {
				continue
			}
			reason = "desktop event loop stalled"
		}
		sample := func(w io.Writer) error { return sampleDesktop(ctx, w) }
		if err := writeFreezeReport(path, reason, time.Unix(0, heartbeat.Load()), sample); err != nil {
			log.Printf("Freeze diagnostics: %v", err)
		}
	}
}

func writeFreezeReport(path, reason string, heartbeat time.Time, sample func(io.Writer) error) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	report, err := os.CreateTemp(dir, ".freeze-*")
	if err != nil {
		return err
	}
	defer os.Remove(report.Name())
	defer report.Close()

	fmt.Fprintf(report, "%s\nCaptured: %s\nReason: %s\nPID: %d\nLast UI heartbeat: %s\n",
		irkkiVersion.Get(), time.Now().Format(time.RFC3339Nano), reason, os.Getpid(), heartbeat.Format(time.RFC3339Nano))
	if release, err := unix.Sysctl("kern.osproductversion"); err == nil {
		fmt.Fprintf(report, "macOS version: %s\n", release)
	}
	for _, field := range []struct{ label, key string }{
		{label: "Last system sleep", key: "kern.sleeptime"},
		{label: "Last system wake", key: "kern.waketime"},
	} {
		if tv, err := unix.SysctlTimeval(field.key); err == nil && tv.Sec != 0 {
			at := time.Unix(tv.Unix())
			fmt.Fprintf(report, "%s: %s\n", field.label, at.Format(time.RFC3339Nano))
		}
	}
	fmt.Fprintln(report, "\nGo goroutine stacks")
	if err := pprof.Lookup("goroutine").WriteTo(report, 2); err != nil {
		return err
	}
	// Publish the Go stacks before the native sample, in case the user force
	// quits while sampling. The same file continues to receive native output.
	if err := os.Rename(report.Name(), path); err != nil {
		return err
	}
	fmt.Fprintln(report, "\nNative macOS process sample")
	if err := sample(report); err != nil {
		_, err = fmt.Fprintf(report, "\nNative sample unavailable: %v\n", err)
		return err
	}
	return nil
}

func sampleDesktop(ctx context.Context, dst io.Writer) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/sample", strconv.Itoa(os.Getpid()), "2", "10", "-file", "/dev/stdout")
	// Give sample a pipe for /dev/stdout. Opening the report itself for
	// native output could overwrite the Go stacks already in it.
	output := struct{ io.Writer }{dst}
	cmd.Stdout, cmd.Stderr = output, output
	cmd.WaitDelay = time.Second
	return cmd.Run()
}
