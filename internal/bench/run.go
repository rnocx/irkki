package bench

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"strconv"
	"sync"
	"time"

	"github.com/rnocx/irkki/internal/irc"
)

// initTime is the earliest moment this package can observe. A launcher can do
// better by exporting IRKKI_BENCH_T0_NS (unix nanoseconds) just before exec.
var initTime = time.Now()

// Host is what a desktop client provides. Every method may be called from the
// runner goroutine; the implementation does whatever thread hand-off its
// toolkit needs, as the connection reader would.
type Host interface {
	// Toolkit names the client ("gio" or "fyne").
	Toolkit() string
	// FrameNote says exactly what Recorder.Frame measures in this client.
	FrameNote() string
	// Setup creates the synthetic network (never connecting) and feeds it the
	// scenario's opening server lines.
	Setup(rec *Recorder) error
	// Ingest hands one server line to the client the way the connection's
	// reader does, and returns when the UI side has filed it. It must record
	// Exec and Call on the recorder.
	Ingest(m irc.Message)
	// Select switches the buffer on screen and returns a token; the frame
	// that shows it reports at least that token to Recorder.Frame.
	Select(channel string) int64
	// ScrollTo scrolls the buffer on screen: 0 is the oldest line, 1 (or
	// more) is following the newest. It returns a token like Select.
	ScrollTo(frac float64) int64
	// Retained is how many lines the client keeps for the channel.
	Retained(channel string) int
}

// Meta describes the run.
type Meta struct {
	Toolkit       string  `json:"toolkit"`
	FrameMeasured string  `json:"frame_measured"`
	GoVersion     string  `json:"go_version"`
	OS            string  `json:"os"`
	Arch          string  `json:"arch"`
	NumCPU        int     `json:"num_cpu"`
	Display       string  `json:"display"`
	Software      string  `json:"software_rendering"`
	Scale         float64 `json:"scale"`
	StartedAt     string  `json:"started_at"`
	T0Source      string  `json:"t0_source"`
	Channels      int     `json:"channels"`
	LinesPerChan  int     `json:"backlog_lines_per_channel"`
	Retained      int     `json:"retained_lines_per_channel"`
	// Scrollback is IRKKI_BENCH_SCROLLBACK, the per-buffer limit the client
	// was configured with (0: its default). RetainedMin and RetainedMax are the
	// fewest and most lines any channel held after the backlog, and
	// RetainedEnd the lines kept over all channels at the end of the run.
	Scrollback  int `json:"scrollback_setting,omitempty"`
	RetainedMin int `json:"retained_min_after_backlog"`
	RetainedMax int `json:"retained_max_after_backlog"`
	RetainedEnd int `json:"retained_total_at_end"`
}

// Usage is the process cost of one phase.
type Usage struct {
	WallS     float64 `json:"wall_s"`
	UserS     float64 `json:"cpu_user_s"`
	SysS      float64 `json:"cpu_sys_s"`
	CPUPct    float64 `json:"cpu_pct"` // 100 = one core fully busy
	CtxVol    int64   `json:"ctx_switches_voluntary"`
	CtxInvol  int64   `json:"ctx_switches_involuntary"`
	RSSEndMB  float64 `json:"rss_end_mb"`
	RSSPeakMB float64 `json:"rss_peak_sampled_mb,omitempty"`
}

type Startup struct {
	FirstFrameMs float64 `json:"first_frame_ms"`
	CPUMs        float64 `json:"cpu_ms_until_first_frame"`
	RSSMB        float64 `json:"rss_mb_at_first_frame"`
}

type Backlog struct {
	Lines          int         `json:"lines_ingested"`
	Total          int         `json:"lines_total"`
	Complete       bool        `json:"ingest_complete"` // false: stopped at the time budget
	Preloaded      int         `json:"lines_preloaded_after_budget,omitempty"`
	IngestS        float64     `json:"ingest_s"`
	SettledS       float64     `json:"ingest_until_ui_quiet_s"`
	LinesPerS      float64     `json:"ingest_lines_per_s"`
	Retained       int         `json:"retained_lines_busy_channel"`
	FirstFrameMs   float64     `json:"first_frame_of_full_buffer_ms"`
	FirstFrameWork float64     `json:"first_frame_work_ms"`
	Usage          Usage       `json:"usage"`
	Ingest         IngestStats `json:"ingest"`
	Frames         FrameStats  `json:"frames_during_ingest"`
}

type Flood struct {
	Target       int         `json:"lines_scheduled"`
	Sent         int         `json:"lines_sent"`
	AchievedRate float64     `json:"achieved_lines_per_s"`
	LagMs        Dist        `json:"send_lag_ms"` // actual send time minus scheduled time
	Usage        Usage       `json:"usage"`
	Frames       FrameStats  `json:"frames"`
	Ingest       IngestStats `json:"ingest"`
	UIBusyPct    float64     `json:"ui_thread_busy_pct"` // frame hooks + ingest callbacks over wall time
	HeapAllocMB  float64     `json:"go_heap_alloc_mb_end"`
	HeapSysMB    float64     `json:"go_heap_sys_mb_end"`
	GCCycles     uint32      `json:"gc_cycles"`
	GCPauseMs    float64     `json:"gc_pause_total_ms"`
}

type Scroll struct {
	Retained int        `json:"retained_lines"`
	Steps    int        `json:"steps"`
	Passes   int        `json:"passes"`
	StepMs   Dist       `json:"step_to_frame_ms"` // scroll request to the frame showing it
	Usage    Usage      `json:"usage"`
	Frames   FrameStats `json:"frames"`
}

type Switch struct {
	Switches int        `json:"switches"`
	AllMs    Dist       `json:"request_to_frame_ms"`
	ColdMs   Dist       `json:"first_round_ms"`
	WarmMs   Dist       `json:"later_rounds_ms"`
	Timeouts int        `json:"timeouts"`
	Usage    Usage      `json:"usage"`
	Frames   FrameStats `json:"frames"`
}

type Idle struct {
	Usage  Usage      `json:"usage"`
	Frames FrameStats `json:"frames"`
	// FramesPerS and wakeups are the number to look at: an idle client should
	// draw nothing and wake rarely.
	WakeupsPerS float64 `json:"ctx_switches_per_s"`
}

type MemPoint struct {
	RSSMB       float64 `json:"rss_mb"`
	PeakRSSMB   float64 `json:"peak_rss_mb"`
	HeapAllocMB float64 `json:"go_heap_alloc_mb_after_gc"`
	HeapInuseMB float64 `json:"go_heap_inuse_mb"`
	HeapSysMB   float64 `json:"go_heap_sys_mb"`
	GoSysMB     float64 `json:"go_runtime_sys_mb"`
}

type Memory struct {
	AfterBacklog *MemPoint `json:"after_backlog,omitempty"`
	AtEnd        *MemPoint `json:"at_end,omitempty"`
}

// Preloader is implemented by a host that can be filled quickly, outside the
// measured path, when it could not ingest the whole backlog in time. all is the
// backlog per channel, and done how many of each channel's lines were already
// ingested. It returns how many lines it added.
type Preloader interface {
	Preload(all [][]Line, done []int) int
}

func envFloat(name string, def float64) float64 {
	if v, err := strconv.ParseFloat(os.Getenv(name), 64); err == nil && v > 0 {
		return v
	}
	return def
}

// Result is the JSON written to IRKKI_BENCH.
type Result struct {
	Meta     Meta              `json:"meta"`
	Startup  *Startup          `json:"startup,omitempty"`
	Backlog  *Backlog          `json:"backlog,omitempty"`
	Flood    *Flood            `json:"flood,omitempty"`
	Scroll   *Scroll           `json:"scroll,omitempty"`
	Switch   *Switch           `json:"switch,omitempty"`
	Idle     *Idle             `json:"idle,omitempty"`
	Memory   Memory            `json:"memory"`
	Failures map[string]string `json:"failures,omitempty"`
}

// Output is the path from IRKKI_BENCH, or "" when the benchmark is off.
func Output() string { return os.Getenv("IRKKI_BENCH") }

// Isolate points every per-user directory at a fresh temp directory and turns
// the on-disk chat log off, so a benchmark never reads or writes the user's
// configuration. Call it before anything touches the config. It returns the
// directory, which the caller may remove.
func Isolate() (string, error) {
	dir, err := os.MkdirTemp("", "irkki-bench-*")
	if err != nil {
		return "", err
	}
	for _, kv := range [][2]string{
		{"HOME", dir}, {"XDG_CONFIG_HOME", filepath.Join(dir, "config")}, {"XDG_DATA_HOME", filepath.Join(dir, "data")},
		{"XDG_CACHE_HOME", filepath.Join(dir, "cache")}, {"XDG_STATE_HOME", filepath.Join(dir, "state")}, {"APPDATA", filepath.Join(dir, "config")},
	} {
		os.Setenv(kv[0], kv[1])
	}
	for _, d := range []string{"config", "data", "cache", "state"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o700); err != nil {
			return dir, err
		}
	}
	cfg, err := os.UserConfigDir()
	if err != nil {
		return dir, err
	}
	if err := os.MkdirAll(filepath.Join(cfg, "irkki"), 0o700); err != nil {
		return dir, err
	}
	// History off: the scenario would otherwise write 200k lines to SQLite in
	// one client and not the other. Both read this same file.
	toml := "credential_store = \"file\"\n\n[history]\nenabled = false\n"
	if n, err := strconv.Atoi(os.Getenv("IRKKI_BENCH_SCROLLBACK")); err == nil && n > 0 {
		// Read by the desktop client only; the terminal client has a fixed limit.
		toml += "\n[desktop]\nscrollback_lines = " + strconv.Itoa(n) + "\n"
	}
	return dir, os.WriteFile(filepath.Join(cfg, "irkki", "config.toml"), []byte(toml), 0o600)
}

// Scale reads IRKKI_BENCH_SCALE (default 1).
func Scale() float64 {
	if v, err := strconv.ParseFloat(os.Getenv("IRKKI_BENCH_SCALE"), 64); err == nil && v > 0 {
		return v
	}
	return 1
}

// T0 is the process start as far as we can tell, and where that came from.
func T0() (time.Time, string) {
	if ns, err := strconv.ParseInt(os.Getenv("IRKKI_BENCH_T0_NS"), 10, 64); err == nil && ns > 0 {
		if t := time.Unix(0, ns); time.Since(t) > 0 && time.Since(t) < 2*time.Minute {
			return t, "launcher (IRKKI_BENCH_T0_NS)"
		}
	}
	return initTime, "go package init of internal/bench"
}

func mb(b int64) float64 { return float64(b) / (1 << 20) }

type meter struct {
	t       time.Time
	u, s    time.Duration
	v, iv   int64
	rec     *Recorder
	mk      mark
	peak    int64
	stop    chan struct{}
	stopped sync.WaitGroup
}

// begin starts measuring a phase. With sample set, RSS is polled every 250 ms.
func begin(rec *Recorder, sample bool) *meter {
	m := &meter{rec: rec, mk: rec.mark(), t: time.Now()}
	m.u, m.s, m.v, m.iv = cpuTimes()
	if sample {
		m.stop = make(chan struct{})
		m.stopped.Add(1)
		go func() {
			defer m.stopped.Done()
			for {
				if r := rssBytes(); r > m.peak {
					m.peak = r
				}
				select {
				case <-m.stop:
					return
				case <-time.After(250 * time.Millisecond):
				}
			}
		}()
	}
	return m
}

func (m *meter) end() (Usage, FrameStats, IngestStats) {
	wall := time.Since(m.t)
	u, s, v, iv := cpuTimes()
	if m.stop != nil {
		close(m.stop)
		m.stopped.Wait()
	}
	us := Usage{WallS: wall.Seconds(), UserS: (u - m.u).Seconds(), SysS: (s - m.s).Seconds(), CtxVol: v - m.v, CtxInvol: iv - m.iv, RSSEndMB: mb(rssBytes())}
	us.CPUPct = 100 * (us.UserS + us.SysS) / wall.Seconds()
	if m.peak > 0 {
		us.RSSPeakMB = mb(m.peak)
	}
	return us, m.rec.frameStats(m.mk, wall), m.rec.ingestStats(m.mk)
}

// quiet waits until no frame has been drawn for 300 ms (at most 10 s).
func quiet(rec *Recorder) time.Duration {
	t := time.Now()
	last, lastAt := rec.Frames(), time.Now()
	for time.Since(t) < 10*time.Second {
		time.Sleep(20 * time.Millisecond)
		if n := rec.Frames(); n != last {
			last, lastAt = n, time.Now()
		} else if time.Since(lastAt) > 300*time.Millisecond {
			return lastAt.Sub(t)
		}
	}
	return time.Since(t)
}

func memPoint() *MemPoint {
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return &MemPoint{RSSMB: mb(rssBytes()), PeakRSSMB: mb(peakRSSBytes()), HeapAllocMB: mb(int64(ms.HeapAlloc)),
		HeapInuseMB: mb(int64(ms.HeapInuse)), HeapSysMB: mb(int64(ms.HeapSys)), GoSysMB: mb(int64(ms.Sys))}
}

// backlogLines is the backlog per channel: BacklogLines, or
// IRKKI_BENCH_LINES to test a client whose buffers hold more than that.
func backlogLines() int {
	if v, err := strconv.Atoi(os.Getenv("IRKKI_BENCH_LINES")); err == nil && v > 0 {
		return v
	}
	return BacklogLines
}

func scaled(n int, scale float64) int { return max(1, int(float64(n)*scale+0.5)) }

// Run drives the whole scenario against host and writes the JSON. It does not
// exit the process. A phase that errors, panics or hangs is recorded under
// failures and the rest still run, unless the host stopped responding.
func Run(host Host, rec *Recorder, t0 time.Time, t0Source, out string) error {
	scale := Scale()
	if p := os.Getenv("IRKKI_BENCH_CPUPROFILE"); p != "" { // optional, for finding out why a phase is slow
		if f, err := os.Create(p); err == nil {
			if pprof.StartCPUProfile(f) == nil {
				defer pprof.StopCPUProfile()
			}
		}
	}
	res := &Result{Failures: map[string]string{}}
	names := ChannelNames()
	res.Meta = Meta{Toolkit: host.Toolkit(), FrameMeasured: host.FrameNote(), GoVersion: runtime.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH,
		NumCPU: runtime.NumCPU(), Display: os.Getenv("DISPLAY"), Software: os.Getenv("LIBGL_ALWAYS_SOFTWARE"), Scale: scale,
		StartedAt: t0.UTC().Format(time.RFC3339), T0Source: t0Source, Channels: Channels, LinesPerChan: scaled(backlogLines(), scale)}
	if n, err := strconv.Atoi(os.Getenv("IRKKI_BENCH_SCROLLBACK")); err == nil && n > 0 {
		res.Meta.Scrollback = n
	}
	wedged := false
	phase := func(name string, limit time.Duration, fn func() error) {
		if wedged {
			res.Failures[name] = "skipped: an earlier phase left the UI unresponsive"
			return
		}
		fmt.Fprintf(os.Stderr, "bench: %s ...\n", name)
		done := make(chan error, 1)
		go func() {
			defer func() {
				if r := recover(); r != nil {
					done <- fmt.Errorf("panic: %v", r)
				}
			}()
			done <- fn()
		}()
		select {
		case err := <-done:
			if err != nil {
				res.Failures[name] = err.Error()
				fmt.Fprintf(os.Stderr, "bench: %s failed: %v\n", name, err)
			}
		case <-time.After(limit):
			res.Failures[name] = fmt.Sprintf("timed out after %s", limit)
			wedged = true
		}
	}

	// 1. Startup: wait for the first frame.
	phase("startup", 2*time.Minute, func() error {
		for {
			if d, ok := rec.FirstFrame(); ok {
				u, s, _, _ := cpuTimes()
				res.Startup = &Startup{FirstFrameMs: float64(d) / 1e6, CPUMs: float64(u+s) / 1e6, RSSMB: mb(rssBytes())}
				return nil
			}
			time.Sleep(5 * time.Millisecond)
		}
	})
	quiet(rec)
	phase("setup", time.Minute, func() error { return host.Setup(rec) })
	quiet(rec)

	// 2. Backlog: every channel's history arrives while Server is on screen,
	// in round-robin chunks so that a client that cannot finish within the
	// time budget still ends up with every channel equally filled.
	phase("backlog", 30*time.Minute, func() error {
		n := scaled(backlogLines(), scale)
		for _, m := range Setup() {
			host.Ingest(m)
		}
		quiet(rec)
		all := make([][]Line, len(names))
		for i := range names {
			all[i] = BacklogFor(i, n)
		}
		budget := time.Duration(envFloat("IRKKI_BENCH_BACKLOG_BUDGET", 150) * float64(time.Second))
		mt := begin(rec, true)
		sent, total := 0, n*len(names)
		got := make([]int, len(names))
		complete := true
		const chunk = 100
	ingest:
		for off := 0; off < n; off += chunk {
			for i := range names {
				for _, l := range all[i][off:min(n, off+chunk)] {
					if time.Since(mt.t) > budget {
						complete = false
						break ingest
					}
					host.Ingest(l.Message())
					sent++
					got[i]++
				}
			}
		}
		ingest := time.Since(mt.t)
		settle := ingest + quiet(rec)
		us, fs, is := mt.end()
		b := &Backlog{Lines: sent, Total: total, Complete: complete, IngestS: ingest.Seconds(), SettledS: settle.Seconds(),
			LinesPerS: float64(sent) / ingest.Seconds(), Usage: us, Frames: fs, Ingest: is}
		res.Backlog = b
		if !complete {
			// Load what is left straight into the model so the later phases
			// see the same buffers either way. It is not part of the numbers above.
			if pl, ok := host.(Preloader); ok {
				// Per channel, only the lines the client would still keep matter.
				b.Preloaded = pl.Preload(all, got)
			}
		}
		b.Retained = host.Retained(names[0])
		res.Meta.Retained = b.Retained
		res.Meta.RetainedMin, res.Meta.RetainedMax = b.Retained, b.Retained
		for _, ch := range names {
			r := host.Retained(ch)
			res.Meta.RetainedMin, res.Meta.RetainedMax = min(res.Meta.RetainedMin, r), max(res.Meta.RetainedMax, r)
		}
		res.Memory.AfterBacklog = memPoint()
		// First frame of the full buffer, cold.
		f0 := rec.Frames()
		t := time.Now()
		tok := host.Select(names[0])
		if !rec.WaitTok(tok, 30*time.Second) {
			return fmt.Errorf("no frame showed %s within 30 s", names[0])
		}
		b.FirstFrameMs = float64(time.Since(t)) / 1e6
		if rec.Frames() > f0 {
			b.FirstFrameWork = rec.lastWorkMs()
		}
		return nil
	})
	quiet(rec)

	// 3. Flood: 200 lines/s over all channels, busy channel on screen.
	phase("flood", 5*time.Minute, func() error {
		secs := float64(FloodSeconds) * scale
		total := int(secs * FloodRate)
		lines := FloodLines(total)
		if tok := host.Select(names[0]); !rec.WaitTok(tok, 30*time.Second) {
			return fmt.Errorf("could not show the busy channel")
		}
		quiet(rec)
		var m0, m1 runtimeMem
		m0.read()
		mt := begin(rec, true)
		start := time.Now()
		var lag []int64
		sent := 0
		limit := time.Duration(secs * float64(time.Second))
		for sent < total && time.Since(start) < limit {
			due := min(total, int(time.Since(start).Seconds()*FloodRate)+1)
			for sent < due && time.Since(start) < limit {
				sched := start.Add(time.Duration(float64(sent) / FloodRate * float64(time.Second)))
				lag = append(lag, int64(time.Since(sched)))
				host.Ingest(lines[sent].Message())
				sent++
			}
			time.Sleep(2 * time.Millisecond)
		}
		// Hold the window open to the full duration if the scheduler outran it.
		if rest := time.Duration(secs*float64(time.Second)) - time.Since(start); rest > 0 {
			time.Sleep(rest)
		}
		us, fs, is := mt.end()
		m1.read()
		f := &Flood{Target: total, Sent: sent, AchievedRate: float64(sent) / us.WallS, LagMs: dist(lag), Usage: us, Frames: fs, Ingest: is,
			HeapAllocMB: mb(int64(m1.ms.HeapAlloc)), HeapSysMB: mb(int64(m1.ms.HeapSys)), GCCycles: m1.ms.NumGC - m0.ms.NumGC,
			GCPauseMs: float64(m1.ms.PauseTotalNs-m0.ms.PauseTotalNs) / 1e6}
		f.UIBusyPct = 100 * (fs.WorkSumMs/1e3 + is.ExecSumS) / us.WallS
		res.Flood = f
		return nil
	})
	quiet(rec)

	// 4. Scroll: bottom to top and back, closed loop (each step waits for its frame).
	phase("scroll", 20*time.Minute, func() error {
		if tok := host.Select(names[0]); !rec.WaitTok(tok, 30*time.Second) {
			return fmt.Errorf("could not show the busy channel")
		}
		quiet(rec)
		retained := host.Retained(names[0])
		if retained <= 0 {
			return fmt.Errorf("busy channel has no lines")
		}
		stepFrac := float64(ScrollStep) / float64(retained)
		var fracs []float64
		for f := 1.0; f > 0; f -= stepFrac {
			fracs = append(fracs, f)
		}
		fracs = append(fracs, 0)
		for i := len(fracs) - 2; i >= 0; i-- {
			fracs = append(fracs, fracs[i])
		}
		mt := begin(rec, false)
		var steps []int64
		to := 0
		for p := 0; p < ScrollPasses; p++ {
			for _, f := range fracs {
				t := time.Now()
				tok := host.ScrollTo(f)
				if !rec.WaitTok(tok, 5*time.Second) {
					to++
					continue
				}
				steps = append(steps, int64(time.Since(t)))
			}
		}
		us, fs, _ := mt.end()
		res.Scroll = &Scroll{Retained: retained, Steps: len(steps), Passes: ScrollPasses, StepMs: dist(steps), Usage: us, Frames: fs}
		if to > 0 {
			return fmt.Errorf("%d scroll steps never produced a frame", to)
		}
		return nil
	})
	quiet(rec)

	// 5. Buffer switching.
	phase("switch", 5*time.Minute, func() error {
		mt := begin(rec, false)
		var all, cold, warm []int64
		to := 0
		for round := 0; round < SwitchRounds; round++ {
			for _, ch := range names {
				t := time.Now()
				tok := host.Select(ch)
				if !rec.WaitTok(tok, 10*time.Second) {
					to++
					continue
				}
				d := int64(time.Since(t))
				all = append(all, d)
				if round == 0 {
					cold = append(cold, d)
				} else {
					warm = append(warm, d)
				}
				time.Sleep(30 * time.Millisecond)
			}
		}
		us, fs, _ := mt.end()
		res.Switch = &Switch{Switches: len(all), AllMs: dist(all), ColdMs: dist(cold), WarmMs: dist(warm), Timeouts: to, Usage: us, Frames: fs}
		return nil
	})
	quiet(rec)

	// 6. Idle.
	phase("idle", 5*time.Minute, func() error {
		if tok := host.Select(names[0]); !rec.WaitTok(tok, 30*time.Second) {
			return fmt.Errorf("could not show the busy channel")
		}
		quiet(rec)
		mt := begin(rec, false)
		time.Sleep(time.Duration(float64(IdleSeconds) * scale * float64(time.Second)))
		us, fs, _ := mt.end()
		res.Idle = &Idle{Usage: us, Frames: fs, WakeupsPerS: float64(us.CtxVol+us.CtxInvol) / us.WallS}
		return nil
	})

	// 7. Memory at the end.
	res.Memory.AtEnd = memPoint()
	for _, ch := range names {
		res.Meta.RetainedEnd += host.Retained(ch)
	}
	if len(res.Failures) == 0 {
		res.Failures = nil
	}
	return write(out, res)
}

func write(path string, res *Result) error {
	b, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

type runtimeMem struct{ ms runtime.MemStats }

func (r *runtimeMem) read() { runtime.ReadMemStats(&r.ms) }

func (r *Recorder) lastWorkMs() float64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.works) == 0 {
		return 0
	}
	return float64(r.works[len(r.works)-1]) / 1e6
}
