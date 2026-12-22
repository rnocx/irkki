//go:build cgo && !ci

package gioui

import (
	"fmt"
	"os"
	"time"

	"gioui.org/app"
	"gioui.org/layout"

	"github.com/rnocx/irkki/internal/bench"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
)

// RunBench runs the hidden desktop benchmark (IRKKI_BENCH=<json path>): the
// normal client start-up against an empty temporary configuration, then the
// shared scenario in internal/bench, fed through session.Network.IngestLine,
// the same path a received line takes. It writes the JSON and exits.
func RunBench(out string) error {
	t0, src := bench.T0()
	dir, err := bench.Isolate()
	if err != nil {
		return err
	}
	app.ID = "local.irkki.irc"
	a, err := New(Options{})
	if err != nil {
		return err
	}
	rec := bench.NewRecorder(t0)
	a.bench = &benchHost{a: a, rec: rec}
	go func() { _ = a.loop() }()
	go func() {
		err := bench.Run(a.bench, rec, t0, src, out)
		_ = os.RemoveAll(dir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "irkki bench:", err)
			os.Exit(1)
		}
		os.Exit(0)
	}()
	app.Main()
	return nil
}

// benchHost is the Gio side of bench.Host. a.bench is nil outside a benchmark.
type benchHost struct {
	a   *App
	rec *bench.Recorder
	n   *network
	// next is the last request token handed out, under the manager lock; a
	// frame reports it once it has laid out everything up to it.
	next int64
}

func (h *benchHost) Toolkit() string { return "gio" }

func (h *benchHost) FrameNote() string {
	return "Gio: duration of one app.FrameEvent in the window loop, from receiving the event to e.Frame returning " +
		"(model lock + layout of the whole UI + op recording + GPU raster + buffer swap). Frames are only produced when something invalidated the window."
}

func (h *benchHost) Setup(rec *bench.Recorder) error {
	a := h.a
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.connect.open = false // New opens Connections when no profile is saved
	sn := a.mgr.Add(core.Profile{ID: "bench", Name: bench.NetworkName, Address: "127.0.0.1:1", Nick: bench.OwnNick})
	n := a.netOf(sn)
	n.Ready = true // as if registered; nothing ever dials
	n.Status = bench.OwnNick + " · connected"
	n.State.Nick = bench.OwnNick
	h.n = n
	a.selectBuffer(n, "Server")
	a.wantFocus = true
	a.mgr.Notify()
	return nil
}

func (h *benchHost) Ingest(m irc.Message) {
	t := time.Now()
	h.n.IngestLine(m, h.rec.Exec)
	h.rec.Call(time.Since(t))
}

func (h *benchHost) request(fn func()) int64 {
	var tok int64
	h.a.update(func() {
		h.next++
		tok = h.next
		fn()
	})
	return tok
}

func (h *benchHost) Select(channel string) int64 {
	return h.request(func() { h.a.selectBuffer(h.n, channel) })
}

func (h *benchHost) ScrollTo(frac float64) int64 {
	return h.request(func() {
		_, b := h.a.currentBuffer()
		v := h.n.view(h.a.sel.name)
		if frac >= 1 {
			v.list.Position.BeforeEnd = false
			v.list.ScrollToEnd = true
			return
		}
		v.list.Position = layout.Position{First: int(frac * float64(len(b.Entries))), BeforeEnd: true}
	})
}

func (h *benchHost) Retained(channel string) int {
	h.a.mgr.Lock()
	defer h.a.mgr.Unlock()
	return len(h.n.State.Buffer(channel).Entries)
}
