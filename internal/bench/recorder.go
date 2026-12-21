package bench

import (
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// Recorder collects what the toolkit hooks report. Frame is called from the
// UI thread once per frame; everything else is read by the runner.
type Recorder struct {
	mu     sync.Mutex
	starts []int64 // frame start, ns since T0
	works  []int64 // frame duration, ns
	execs  []int64 // UI-side cost of one ingested line, ns
	calls  []int64 // producer-side time a line took to hand over, ns
	swaps  []int64 // buffer-swap time inside a frame, ns (toolkits that can split it out)
	tok    atomic.Int64
	frames atomic.Int64
	first  atomic.Int64 // end of the first frame, ns since T0 (0 = none yet)
	t0     time.Time
}

// NewRecorder returns a recorder whose clock starts at t0.
func NewRecorder(t0 time.Time) *Recorder { return &Recorder{t0: t0} }

// Frame records one finished frame. start is when the toolkit began it, tok the
// highest request token whose effect the frame included.
func (r *Recorder) Frame(start time.Time, tok int64) {
	end := time.Now()
	r.mu.Lock()
	r.starts = append(r.starts, int64(start.Sub(r.t0)))
	r.works = append(r.works, int64(end.Sub(start)))
	r.mu.Unlock()
	if tok > r.tok.Load() {
		r.tok.Store(tok)
	}
	r.first.CompareAndSwap(0, int64(end.Sub(r.t0))+1)
	r.frames.Add(1)
}

// Swap notes how long the buffer swap inside the current frame took, for
// toolkits whose hook can see it. Call it before Frame.
func (r *Recorder) Swap(d time.Duration) {
	r.mu.Lock()
	r.swaps = append(r.swaps, int64(d))
	r.mu.Unlock()
}

// Exec notes how long the UI side spent filing one ingested line.
func (r *Recorder) Exec(d time.Duration) {
	r.mu.Lock()
	r.execs = append(r.execs, int64(d))
	r.mu.Unlock()
}

// Call notes how long handing one line to the UI took the producer.
func (r *Recorder) Call(d time.Duration) {
	r.mu.Lock()
	r.calls = append(r.calls, int64(d))
	r.mu.Unlock()
}

// Frames is the number of frames drawn so far.
func (r *Recorder) Frames() int64 { return r.frames.Load() }

// FirstFrame is the time of the end of the first frame since T0, or false.
func (r *Recorder) FirstFrame() (time.Duration, bool) {
	f := r.first.Load()
	return time.Duration(f - 1), f != 0
}

// Reached reports whether a frame that includes request tok has finished.
func (r *Recorder) Reached(tok int64) bool { return r.tok.Load() >= tok }

// WaitTok blocks until a frame includes tok, or the timeout passes.
func (r *Recorder) WaitTok(tok int64, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for !r.Reached(tok) {
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(200 * time.Microsecond)
	}
	return true
}

// mark is a position in the recorder, for slicing out one phase.
type mark struct{ frames, execs, calls, swaps int }

func (r *Recorder) mark() mark {
	r.mu.Lock()
	defer r.mu.Unlock()
	return mark{len(r.starts), len(r.execs), len(r.calls), len(r.swaps)}
}

// FrameStats summarises frames and ingestion since a mark.
type FrameStats struct {
	Frames int `json:"frames"`
	// Work is the per-frame duration the toolkit hook measures (see Meta).
	WorkMs Dist `json:"frame_work_ms"`
	// Interval is start-to-start time between consecutive frames of the phase.
	IntervalMs Dist `json:"frame_interval_ms"`
	// Long counts frames whose work took more than 16.7 ms / 33 ms.
	Long16 int `json:"frames_work_over_16_7ms"`
	Long33 int `json:"frames_work_over_33ms"`
	// Stalls counts gaps between consecutive frames of more than 33 / 100 ms
	// while frames were being produced (a frame-rate measure that does not
	// depend on how long the draw itself took).
	Gap33  int     `json:"frame_gaps_over_33ms"`
	Gap100 int     `json:"frame_gaps_over_100ms"`
	FPS    float64 `json:"frames_per_s"`
	// SwapMs is the part of the frame spent in the buffer swap, where the
	// toolkit lets us see it (Fyne). A swap that waits for vsync shows up here.
	SwapMs Dist `json:"swap_ms,omitempty"`
	// WorkSumMs is the total time spent in frame hooks.
	WorkSumMs float64 `json:"frame_work_total_ms"`
}

// IngestStats summarises line hand-over.
type IngestStats struct {
	Lines int `json:"lines"`
	// ExecMs is the UI-side cost of filing one line (inside the toolkit's
	// own queue callback; it excludes waiting for the UI thread).
	ExecMs Dist `json:"ui_exec_ms"`
	// CallMs is how long the producer was blocked per line, including waiting
	// for the UI thread or lock, like the connection reader goroutine.
	CallMs   Dist    `json:"producer_call_ms"`
	ExecSumS float64 `json:"ui_exec_total_s"`
}

// Dist is a distribution in milliseconds.
type Dist struct {
	P50  float64 `json:"p50"`
	P95  float64 `json:"p95"`
	P99  float64 `json:"p99"`
	Max  float64 `json:"max"`
	Mean float64 `json:"mean"`
}

func dist(ns []int64) Dist {
	if len(ns) == 0 {
		return Dist{}
	}
	s := append([]int64(nil), ns...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	pick := func(p float64) float64 {
		i := int(p*float64(len(s)-1) + 0.5)
		return float64(s[i]) / 1e6
	}
	var sum int64
	for _, v := range s {
		sum += v
	}
	return Dist{P50: pick(.50), P95: pick(.95), P99: pick(.99), Max: float64(s[len(s)-1]) / 1e6, Mean: float64(sum) / float64(len(s)) / 1e6}
}

func (r *Recorder) frameStats(m mark, wall time.Duration) FrameStats {
	r.mu.Lock()
	starts := append([]int64(nil), r.starts[m.frames:]...)
	works := append([]int64(nil), r.works[m.frames:]...)
	swaps := append([]int64(nil), r.swaps[m.swaps:]...)
	r.mu.Unlock()
	fs := FrameStats{Frames: len(works), WorkMs: dist(works), SwapMs: dist(swaps)}
	var sum int64
	for _, w := range works {
		sum += w
		if w > 16_700_000 {
			fs.Long16++
		}
		if w > 33_000_000 {
			fs.Long33++
		}
	}
	fs.WorkSumMs = float64(sum) / 1e6
	var gaps []int64
	for i := 1; i < len(starts); i++ {
		g := starts[i] - starts[i-1]
		gaps = append(gaps, g)
		if g > 33_000_000 {
			fs.Gap33++
		}
		if g > 100_000_000 {
			fs.Gap100++
		}
	}
	fs.IntervalMs = dist(gaps)
	if wall > 0 {
		fs.FPS = float64(len(works)) / wall.Seconds()
	}
	return fs
}

func (r *Recorder) ingestStats(m mark) IngestStats {
	r.mu.Lock()
	execs := append([]int64(nil), r.execs[m.execs:]...)
	calls := append([]int64(nil), r.calls[m.calls:]...)
	r.mu.Unlock()
	is := IngestStats{Lines: len(calls), ExecMs: dist(execs), CallMs: dist(calls)}
	for _, e := range execs {
		is.ExecSumS += float64(e) / 1e9
	}
	return is
}
