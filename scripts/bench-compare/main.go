// bench-compare reads the JSON files that scripts/bench-desktop.sh writes
// (<dir>/<toolkit>-<n>.json) and prints a markdown table: the median over runs
// for each toolkit and the ratio of the Gio median to each Fyne median.
//
//	go run ./scripts/bench-compare results            # every toolkit found
//	go run ./scripts/bench-compare -out table.md results
//
// Toolkit names are the file name prefixes: gio, fyne, fyne-tuned.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type metric struct {
	label, path, unit string
	higherBetter      bool
}

type section struct {
	title   string
	metrics []metric
}

var sections = []section{
	{"Startup", []metric{
		{"first frame", "startup.first_frame_ms", "ms", false},
		{"CPU used until first frame", "startup.cpu_ms_until_first_frame", "ms", false},
		{"RSS at first frame", "startup.rss_mb_at_first_frame", "MB", false},
	}},
	{"Backlog load (20 × 10,000 lines)", []metric{
		{"lines ingested (of 200,000)", "backlog.lines_ingested", "lines", true},
		{"ingest throughput", "backlog.ingest_lines_per_s", "lines/s", true},
		{"UI-side cost per line, p50", "backlog.ingest.ui_exec_ms.p50", "ms", false},
		{"UI-side cost per line, p95", "backlog.ingest.ui_exec_ms.p95", "ms", false},
		{"ingest wall time", "backlog.ingest_s", "s", false},
		{"first frame of a full buffer (cold switch)", "backlog.first_frame_of_full_buffer_ms", "ms", false},
		{"CPU during ingest (100 = one core)", "backlog.usage.cpu_pct", "%", false},
		{"frames drawn during ingest", "backlog.frames_during_ingest.frames", "frames", false},
		{"lines kept in the busy buffer", "backlog.retained_lines_busy_channel", "lines", true},
	}},
	{"Sustained flood (200 lines/s, 30 s, busy channel on screen)", []metric{
		{"lines/s actually delivered", "flood.achieved_lines_per_s", "lines/s", true},
		{"delivery lag behind schedule, p95", "flood.send_lag_ms.p95", "ms", false},
		{"UI-side cost per line, p50", "flood.ingest.ui_exec_ms.p50", "ms", false},
		{"frames drawn", "flood.frames.frames", "frames", true},
		{"frame work, p50", "flood.frames.frame_work_ms.p50", "ms", false},
		{"frame work, p95", "flood.frames.frame_work_ms.p95", "ms", false},
		{"frame work, p99", "flood.frames.frame_work_ms.p99", "ms", false},
		{"frame work, max", "flood.frames.frame_work_ms.max", "ms", false},
		{"frames with work > 16.7 ms", "flood.frames.frames_work_over_16_7ms", "frames", false},
		{"frames with work > 33 ms", "flood.frames.frames_work_over_33ms", "frames", false},
		{"gaps between frames > 33 ms", "flood.frames.frame_gaps_over_33ms", "gaps", false},
		{"gaps between frames > 100 ms", "flood.frames.frame_gaps_over_100ms", "gaps", false},
		{"frame interval, p95", "flood.frames.frame_interval_ms.p95", "ms", false},
		{"frame interval, max", "flood.frames.frame_interval_ms.max", "ms", false},
		{"UI thread busy (frames + ingest callbacks)", "flood.ui_thread_busy_pct", "%", false},
		{"process CPU (100 = one core)", "flood.usage.cpu_pct", "%", false},
		{"RSS peak (sampled)", "flood.usage.rss_peak_sampled_mb", "MB", false},
		{"Go heap in use at end", "flood.go_heap_alloc_mb_end", "MB", false},
		{"GC pause total", "flood.gc_pause_total_ms", "ms", false},
	}},
	{"Scrolling (bottom → top → bottom ×3, 25 lines per step)", []metric{
		{"steps completed", "scroll.steps", "steps", true},
		{"request → frame, p50", "scroll.step_to_frame_ms.p50", "ms", false},
		{"request → frame, p95", "scroll.step_to_frame_ms.p95", "ms", false},
		{"request → frame, max", "scroll.step_to_frame_ms.max", "ms", false},
		{"frame work, p50", "scroll.frames.frame_work_ms.p50", "ms", false},
		{"frame work, p95", "scroll.frames.frame_work_ms.p95", "ms", false},
		{"frame work, p99", "scroll.frames.frame_work_ms.p99", "ms", false},
		{"frame work, max", "scroll.frames.frame_work_ms.max", "ms", false},
		{"frames with work > 16.7 ms", "scroll.frames.frames_work_over_16_7ms", "frames", false},
		{"frames with work > 33 ms", "scroll.frames.frames_work_over_33ms", "frames", false},
		{"process CPU (100 = one core)", "scroll.usage.cpu_pct", "%", false},
	}},
	{"Buffer switching (20 channels × 5 rounds)", []metric{
		{"request → frame, p50", "switch.request_to_frame_ms.p50", "ms", false},
		{"request → frame, p95", "switch.request_to_frame_ms.p95", "ms", false},
		{"request → frame, max", "switch.request_to_frame_ms.max", "ms", false},
		{"first round (cold), p50", "switch.first_round_ms.p50", "ms", false},
		{"later rounds (warm), p50", "switch.later_rounds_ms.p50", "ms", false},
		{"frame work, p95", "switch.frames.frame_work_ms.p95", "ms", false},
		{"timeouts", "switch.timeouts", "", false},
	}},
	{"Idle (20 s, nothing happening)", []metric{
		{"process CPU (100 = one core)", "idle.usage.cpu_pct", "%", false},
		{"frames drawn", "idle.frames.frames", "frames", false},
		{"frames per second", "idle.frames.frames_per_s", "fps", false},
		{"context switches per second (wakeup proxy)", "idle.ctx_switches_per_s", "/s", false},
	}},
	{"Memory", []metric{
		{"RSS after backlog", "memory.after_backlog.rss_mb", "MB", false},
		{"Go heap after backlog (post-GC)", "memory.after_backlog.go_heap_alloc_mb_after_gc", "MB", false},
		{"RSS at end", "memory.at_end.rss_mb", "MB", false},
		{"Go heap at end (post-GC)", "memory.at_end.go_heap_alloc_mb_after_gc", "MB", false},
		{"Go heap in use at end", "memory.at_end.go_heap_inuse_mb", "MB", false},
		{"peak RSS over the run", "memory.at_end.peak_rss_mb", "MB", false},
	}},
}

var order = []string{"fyne", "fyne-tuned", "gio"}

var names = map[string]string{"fyne": "Fyne", "fyne-tuned": "Fyne (tuned)", "gio": "Gio"}

func main() {
	out := flag.String("out", "", "write the table here instead of stdout")
	flag.Parse()
	dir := "results"
	if flag.NArg() > 0 {
		dir = flag.Arg(0)
	}
	runs := load(dir)
	if len(runs) == 0 {
		fmt.Fprintln(os.Stderr, "bench-compare: no <toolkit>-<n>.json files in", dir)
		os.Exit(1)
	}
	var kits []string
	for _, k := range order {
		if len(runs[k]) > 0 {
			kits = append(kits, k)
		}
	}
	for k := range runs {
		if !contains(kits, k) {
			kits = append(kits, k)
		}
	}
	var b strings.Builder
	w := func(f string, a ...any) { fmt.Fprintf(&b, f, a...) }
	var fynes []string
	for _, k := range kits {
		if strings.HasPrefix(k, "fyne") {
			fynes = append(fynes, k)
		}
	}
	for _, k := range kits {
		w("- **%s**: %d run(s), median shown", label(k), len(runs[k]))
		if m := runs[k][0].vals["meta.num_cpu"]; m != 0 {
			w(", %d CPU cores", int(m))
		}
		w("\n")
	}
	w("\n")
	for _, s := range sections {
		w("### %s\n\n| Metric | |", s.title)
		for _, k := range kits {
			w(" %s |", label(k))
		}
		for _, f := range fynes {
			if contains(kits, "gio") {
				w(" Gio / %s |", label(f))
			}
		}
		w("\n|---|---|")
		for range kits {
			w("---:|")
		}
		for _, f := range fynes {
			if contains(kits, "gio") {
				_ = f
				w("---:|")
			}
		}
		w("\n")
		for _, m := range s.metrics {
			dir := "↓"
			if m.higherBetter {
				dir = "↑"
			}
			w("| %s | %s %s |", m.label, dir, m.unit)
			med := map[string]float64{}
			have := map[string]bool{}
			for _, k := range kits {
				v, ok := median(runs[k], m.path)
				med[k], have[k] = v, ok
				if ok {
					w(" %s |", num(v))
				} else {
					w(" – |")
				}
			}
			for _, f := range fynes {
				if !contains(kits, "gio") {
					continue
				}
				if have["gio"] && have[f] && med[f] != 0 {
					w(" %s× |", ratio(med["gio"]/med[f]))
				} else {
					w(" – |")
				}
			}
			w("\n")
		}
		w("\n")
	}
	w("↓ lower is better, ↑ higher is better. “–” means the phase did not produce that number (see below). A ratio is Gio's median divided by that Fyne build's median.\n\n")
	w("### Phases that did not complete\n\n")
	any := false
	for _, k := range kits {
		for i, r := range runs[k] {
			for key, msg := range r.failures {
				any = true
				w("- %s run %d, %s: %s\n", label(k), i+1, key, msg)
			}
			if v, ok := r.vals["backlog.ingest_complete"]; ok && v == 0 {
				any = true
				w("- %s run %d, backlog: stopped at the time budget after %d of %d lines (the rest was loaded straight into the model)\n",
					label(k), i+1, int(r.vals["backlog.lines_ingested"]), int(r.vals["backlog.lines_total"]))
			}
		}
	}
	if !any {
		w("None.\n")
	}
	w("\n### What a frame is\n\n")
	for _, k := range kits {
		w("- **%s**: %s\n", label(k), runs[k][0].note)
	}
	if *out != "" {
		if err := os.WriteFile(*out, []byte(b.String()), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	fmt.Print(b.String())
}

type runData struct {
	vals     map[string]float64
	failures map[string]string
	note     string
}

// load reads <dir>/<toolkit>-<n>.json, grouped by toolkit.
func load(dir string) map[string][]runData {
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	sort.Strings(files)
	pat := regexp.MustCompile(`^(.+)-(\d+)\.json$`)
	out := map[string][]runData{}
	for _, f := range files {
		m := pat.FindStringSubmatch(filepath.Base(f))
		if m == nil {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var raw map[string]any
		if json.Unmarshal(data, &raw) != nil {
			fmt.Fprintln(os.Stderr, "bench-compare: skipping unreadable", f)
			continue
		}
		r := runData{vals: map[string]float64{}, failures: map[string]string{}}
		flatten("", raw, r.vals)
		if fl, ok := raw["failures"].(map[string]any); ok {
			for k, v := range fl {
				r.failures[k], _ = v.(string)
			}
		}
		if meta, ok := raw["meta"].(map[string]any); ok {
			r.note, _ = meta["frame_measured"].(string)
		}
		out[m[1]] = append(out[m[1]], r)
	}
	return out
}

func flatten(prefix string, v any, out map[string]float64) {
	switch x := v.(type) {
	case map[string]any:
		for k, c := range x {
			if prefix == "" {
				flatten(k, c, out)
			} else {
				flatten(prefix+"."+k, c, out)
			}
		}
	case float64:
		out[prefix] = x
	case bool:
		if x {
			out[prefix] = 1
		} else {
			out[prefix] = 0
		}
	}
}

// median of a metric over the runs that have it.
func median(rs []runData, path string) (float64, bool) {
	var v []float64
	for _, r := range rs {
		if x, ok := r.vals[path]; ok {
			v = append(v, x)
		}
	}
	if len(v) == 0 {
		return 0, false
	}
	sort.Float64s(v)
	if len(v)%2 == 1 {
		return v[len(v)/2], true
	}
	return (v[len(v)/2-1] + v[len(v)/2]) / 2, true
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func label(k string) string {
	if n, ok := names[k]; ok {
		return n
	}
	return k
}

func num(v float64) string {
	switch {
	case v == 0:
		return "0"
	case v >= 1000:
		return fmt.Sprintf("%.0f", v)
	case v >= 100:
		return fmt.Sprintf("%.1f", v)
	case v >= 1:
		return fmt.Sprintf("%.2f", v)
	}
	return fmt.Sprintf("%.3f", v)
}

func ratio(r float64) string {
	if r > 0 && r < 0.01 {
		return "<0.01"
	}
	return fmt.Sprintf("%.2f", r)
}
