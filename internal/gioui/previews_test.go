//go:build cgo && !ci

package gioui

import (
	"context"
	"errors"
	"image"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/preview"
)

type fakePreviewer struct {
	calls atomic.Int32
	page  *preview.Result
	img   *preview.Result
	err   error
	block chan struct{}
}

func (f *fakePreviewer) Image(ctx context.Context, raw string) (*preview.Result, error) {
	f.calls.Add(1)
	return f.img, f.err
}
func (f *fakePreviewer) Page(ctx context.Context, raw string) (*preview.Result, error) {
	f.calls.Add(1)
	if f.block != nil {
		select {
		case <-f.block:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return f.page, f.err
}

func TestIsImageURL(t *testing.T) {
	for raw, want := range map[string]bool{
		"https://x.example/a.PNG":                       true,
		"https://x.example/a.webp?size=1":               true,
		"https://x.example/page":                        false,
		"https://x.example/files/f.php?h=1&p=1#pic.jpg": true,
		"https://x.example/files/f.php?h=1#pic.jpg":     false,
		"https://x.example/doc.pdf":                     false,
	} {
		if got := isImageURL(raw); got != want {
			t.Errorf("isImageURL(%q) = %v", raw, got)
		}
	}
}

func TestPreviewOnlyFetchesWhenAskedAndShowsResult(t *testing.T) {
	a := demoApp(t)
	fp := &fakePreviewer{
		page: &preview.Result{URL: "https://example.org/final", Title: "Example page", Description: "About it", ImageURL: "https://example.org/pic.png"},
		img:  &preview.Result{URL: "https://example.org/pic.png", Image: image.NewNRGBA(image.Rect(0, 0, 40, 30))},
	}
	a.previewer = fp
	a.mgr.Lock()
	// Rendering lines with links never touches the network.
	n := a.networks()[0]
	a.selectBuffer(n, "#irkki")
	if fp.calls.Load() != 0 || !a.previewEnabled() {
		t.Fatal("previews fetched on their own")
	}
	a.showPreview("https://example.org/post", false)
	d := a.dlg
	a.mgr.Unlock()
	waitFor(t, a, "page preview", func() bool { return a.dlg == d && d.title == "Example page" })
	a.mgr.Lock()
	if !strings.Contains(strings.Join(d.paras, "|"), "About it") || action(t, d, "Load thumbnail") == nil {
		t.Errorf("preview dialog: %+v", d)
	}
	action(t, d, "Load thumbnail").run()
	a.mgr.Unlock()
	waitFor(t, a, "thumbnail", func() bool { return a.dlg != nil && a.dlg.image != nil })
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if fp.calls.Load() != 2 || a.previewJobs != 0 {
		t.Errorf("calls=%d jobs=%d", fp.calls.Load(), a.previewJobs)
	}
	a.closeDialog()

	// Errors are shown, with a retry.
	fp.err = errors.New("link does not return an HTML page")
	a.showPreview("https://example.org/x", false)
	a.mgr.Unlock()
	waitFor(t, a, "error", func() bool {
		return a.dlg != nil && strings.Contains(strings.Join(a.dlg.paras, " "), "Preview unavailable")
	})
	a.mgr.Lock()
	action(t, a.dlg, "Retry")
	a.closeDialog()
}

func TestPreviewLimitsConcurrencyAndCancels(t *testing.T) {
	a := demoApp(t)
	fp := &fakePreviewer{block: make(chan struct{}), page: &preview.Result{URL: "u"}}
	a.previewer = fp
	a.mgr.Lock()
	a.showPreview("https://example.org/1", false)
	cancel := a.dlg.actions[0]
	a.previewJobs = maxPreviewJobs // two in flight
	a.showPreview("https://example.org/3", false)
	if a.notice == nil || !strings.Contains(a.notice.text, "Two previews") {
		t.Error("no limit notice")
	}
	a.previewJobs = 1
	cancel.run() // Cancel aborts the request through its context
	a.mgr.Unlock()
	deadline := time.Now().Add(20 * time.Second)
	for fp.calls.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	waitFor(t, a, "job released", func() bool { return a.previewJobs == 0 })
}

func TestPreviewSettingHidesButtons(t *testing.T) {
	a := demoApp(t)
	a.applyConfig(core.Config{Theme: core.ThemeSettings{Name: "Irkki"}, Desktop: &core.DesktopSettings{HidePreviews: true}})
	if a.previewEnabled() {
		t.Error("previews still offered")
	}
	a.applyConfig(core.Config{Theme: core.ThemeSettings{Name: "Irkki"}})
	if !a.previewEnabled() {
		t.Error("previews should be offered by default (nothing loads until pressed)")
	}
}
