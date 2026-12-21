# Desktop benchmark

A hidden mode in both desktop clients (Fyne on `bench-fyne`, Gio on `gio-ui`) runs one fixed scenario and writes a JSON file. It is off unless `IRKKI_BENCH=<output.json>` is set. It never opens a socket, and it points `HOME` and `XDG_*` at a temporary directory, with chat history off, so it cannot read or change your configuration.

```sh
scripts/bench-desktop.sh -n 3 -o results      # build, run 3 times, write results/<toolkit>-<n>.json
go run ./scripts/bench-compare results        # median table (markdown)
```

`IRKKI_BENCH_SCALE=0.05` shrinks line counts and durations for a smoke test. `IRKKI_BENCH_BACKLOG_BUDGET=<seconds>` (default 150) caps how long the backlog may take; a client that cannot finish gets the rest loaded without measurement and the JSON says so. `IRKKI_BENCH_CPUPROFILE=<file>` writes a CPU profile of the whole run.

## The scenario (`internal/bench`, identical on both branches)

Lines are generated from a fixed seed and delivered as parsed IRC `PRIVMSG` messages through each client's normal receive path (Gio: `session.Network.IngestLine`, which is the connection reader's script filter plus `handleIRC` under the manager lock; Fyne: the script filter, then `fyne.DoAndWait(view.event)`, as `pumpIRC` does).

1. **Startup**: process start to the end of the first frame.
2. **Backlog**: 20 channels × 10,000 lines, in round-robin chunks, Server on screen. Then a cold switch to the first channel.
3. **Flood**: 200 lines/s for 30 s over the 20 channels (busy channel 25%), busy channel on screen.
4. **Scroll**: bottom to top and back, three times, 25 lines per step; each step waits for the frame that shows it.
5. **Switch**: all 20 buffers, 5 rounds; time from the request to the frame that shows the buffer.
6. **Idle**: 20 s of nothing.
7. **Memory**: RSS and Go heap after the backlog and at the end.

Fyne keeps at most 1,000 lines per buffer, so a "10,000-line buffer" holds 1,000 lines there. Gio keeps `[desktop] scrollback_lines` (default 10,000), so the same scenario fills its buffers to that limit: compare the `retained_*` fields, not just the lines sent.

Knobs for the Gio scrollback (they are read by the benchmark's isolated configuration and do nothing for Fyne): `IRKKI_BENCH_SCROLLBACK=<n>` writes `scrollback_lines = n`, and `IRKKI_BENCH_LINES=<n>` replaces the 10,000 backlog lines per channel, so a limit above 10,000 can actually be filled. The JSON records `scrollback_setting`, the fewest and most lines any channel held after the backlog and the total at the end.

## What a frame is

- **Gio**: one `app.FrameEvent`, from receiving the event to `e.Frame` returning: lock, layout of the whole window, op recording, GPU raster and swap. Gio only draws when something invalidated the window.
- **Fyne**: one repaint in the GLFW driver (`repaintWindow`): `EnsureMinSize`, painting the object tree, and `SwapBuffers` (`swap_ms` is the swap alone). The hook is a small patch to a copy of Fyne made by `scripts/bench-fynepatch`; the module cache and `go.mod` are not touched. Widget layout and model updates happen earlier on the same thread, inside `fyne.Do` callbacks, and are reported as `ui_exec_ms`. Fyne repaints from a 60 Hz tick, only when the canvas is dirty.

So frame work is not the same slice of the work in the two toolkits. Compare `ui_thread_busy_pct` (frames plus ingest callbacks over wall time), frame intervals, request-to-frame latencies and process CPU as well as `frame_work_ms`. Long-frame counts use frame work (> 16.7 ms, > 33 ms); gap counts use the time between consecutive frame starts.

Fyne is built twice: as shipped (`fyne`), and with `-tags migrated_fynedo` (`fyne-tuned`), which removes Fyne's per-call goroutine check.

## Scrollback measurements

`[desktop] scrollback_lines` (default 10,000) was measured at 1,000, 10,000 and 50,000 under Xvfb with software rendering: memory is about 0.4 KB of Go heap per retained line (roughly 1 KB of RSS), while ingest, buffer switching, scrolling and flood handling barely change; 10,000 stays the default. The full tables, the llvmpipe caveats and what was not measured are in `bench/scrollback-linux.md` of the project files (`/mnt/project-files/gio-ui/bench/`). Run it again with, for example:

```sh
IRKKI_BENCH_SCROLLBACK=50000 IRKKI_BENCH_LINES=60000 IRKKI_BENCH_BACKLOG_BUDGET=900 IRKKI_BENCH=out.json LIBGL_ALWAYS_SOFTWARE=1 xvfb-run -a ./irkki --gui
```
