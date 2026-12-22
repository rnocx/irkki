//go:build cgo && !ci

package gioui

import (
	"context"
	"image"
	"net/url"
	"path"
	"strings"
	"time"

	"gioui.org/op/paint"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/preview"
)

// Link previews are opt-in twice: the setting only decides whether lines show a
// "preview" button, and nothing is fetched until that button is pressed. The
// fetch itself is internal/preview, which only talks to public addresses.

// previewer is what the window needs from internal/preview; tests substitute it.
type previewer interface {
	Image(ctx context.Context, raw string) (*preview.Result, error)
	Page(ctx context.Context, raw string) (*preview.Result, error)
}

const maxPreviewJobs = 2

// isImageURL says whether the link points at a picture, including Jirafeau's
// f.php preview links that carry the file name in the fragment.
func isImageURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	imagePath := u.Path
	if path.Base(u.Path) == "f.php" && u.Query().Get("p") == "1" && u.Fragment != "" {
		imagePath = u.Fragment
	}
	switch strings.ToLower(path.Ext(imagePath)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
		return true
	}
	return false
}

func (a *App) fetcher() previewer {
	if a.previewer != nil {
		return a.previewer
	}
	return preview.New()
}

// showPreview fetches and shows a preview of raw. It is the only place that
// starts a preview request, and only a button press gets here.
func (a *App) showPreview(raw string, asImage bool) {
	if a.previewJobs >= maxPreviewJobs {
		a.showNotice("Previews", "Two previews are loading. Try again shortly.")
		return
	}
	a.previewJobs++
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	d := &dialogState{title: "Link preview", width: 560, paras: []string{"Loading " + raw + "…"}}
	d.actions = []*dlgAction{{label: "Cancel", run: func() { cancel(); a.closeDialog() }}}
	d.onClose = d.actions[0].run
	a.openDialog(d)
	f := a.fetcher()
	go func() {
		defer cancel()
		var res *preview.Result
		var err error
		if asImage {
			res, err = f.Image(ctx, raw)
		} else {
			res, err = f.Page(ctx, raw)
		}
		a.update(func() {
			a.previewJobs--
			if a.dlg != d {
				return // cancelled or replaced
			}
			a.fillPreview(d, raw, res, err)
		})
	}()
}

func (a *App) fillPreview(d *dialogState, raw string, res *preview.Result, err error) {
	d.actions = []*dlgAction{{label: "Close", primary: true, run: a.closeDialog}}
	d.onClose = nil
	if err != nil {
		d.paras = []string{"Preview unavailable: " + err.Error(), raw}
		d.actions = append([]*dlgAction{{label: "Retry", run: func() { a.closeDialog(); a.showPreview(raw, isImageURL(raw)) }}}, d.actions...)
		return
	}
	d.paras = nil
	if res.Image != nil {
		d.setImage(res.Image)
	} else {
		title := res.Title
		if title == "" {
			title = res.URL
		}
		d.title = title
		if res.Description != "" {
			d.paras = append(d.paras, res.Description)
		}
		if res.ImageURL != "" {
			img := res.ImageURL
			d.actions = append([]*dlgAction{{label: "Load thumbnail", run: func() { a.closeDialog(); a.showPreview(img, true) }}}, d.actions...)
		}
	}
	d.paras = append(d.paras, res.URL)
	final := res.URL
	d.actions = append([]*dlgAction{{label: "Open original", run: func() { openLink(final) }}}, d.actions...)
}

func (d *dialogState) setImage(img image.Image) {
	d.image = img
	d.imageOp = paint.NewImageOp(img)
}

// previewEnabled reports whether lines show preview buttons.
func (a *App) previewEnabled() bool { return a.linkPreviews }

func (a *App) setLinkPreviews(on bool) {
	a.linkPreviews = on
	a.saveDesktop(func(d *core.DesktopSettings) { d.HidePreviews = !on })
}
