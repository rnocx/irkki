package ui

import (
	"context"
	"net/url"
	"path"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
	"github.com/rnocx/irkki/internal/preview"
)

func (v *view) cancelPreviews() {
	for _, cancel := range v.previewJobs {
		cancel()
	}
	v.previewJobs = nil
}
func previewLinks(text string) []string {
	var links []string
	seen := map[string]bool{}
	for _, raw := range linkPattern.FindAllString(plainIRC(text), -1) {
		raw = strings.TrimRight(raw, ".,!?;:)]}")
		if !seen[raw] {
			seen[raw] = true
			links = append(links, raw)
		}
		if len(links) == 3 {
			break
		}
	}
	return links
}
func isImageURL(raw string) bool {
	u, e := url.Parse(raw)
	if e != nil {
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
func (v *view) previewControls(text string) fyne.CanvasObject {
	links := previewLinks(text)
	if len(links) == 0 {
		return nil
	}
	stack := container.NewVBox()
	for _, raw := range links {
		raw := raw
		slot := container.NewVBox()
		imageLink := isImageURL(raw)
		label := "[preview link]"
		if imageLink {
			label = "[preview image]"
		}
		var button *widget.Button
		button = flatButton(label, func() { v.loadPreview(raw, imageLink, slot, button) })
		stack.Add(container.NewVBox(container.NewHBox(button), slot))
	}
	return stack
}
func (v *view) loadPreview(raw string, imageLink bool, slot *fyne.Container, button *widget.Button) {
	if len(v.previewJobs) >= 2 {
		slot.Objects = []fyne.CanvasObject{widget.NewLabel("Two previews are loading. Try again shortly.")}
		slot.Refresh()
		return
	}
	if v.previewJobs == nil {
		v.previewJobs = map[string]context.CancelFunc{}
	}
	key := profileID()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	v.previewJobs[key] = cancel
	gen := v.generation
	button.Disable()
	button.SetText("Loading…")
	go func() {
		fetcher := preview.New()
		var result *preview.Result
		var err error
		if imageLink {
			result, err = fetcher.Image(ctx, raw)
		} else {
			result, err = fetcher.Page(ctx, raw)
		}
		fyne.Do(func() {
			defer cancel()
			delete(v.previewJobs, key)
			if gen != v.generation || (v.workspace != nil && v.workspace.closed) {
				return
			}
			button.Enable()
			button.SetText("Hide preview")
			if err != nil {
				button.SetText("Retry preview")
				notice := widget.NewLabel("Preview unavailable: " + err.Error())
				notice.Wrapping = fyne.TextWrapBreak
				slot.Objects = []fyne.CanvasObject{notice}
				slot.Refresh()
				return
			}
			slot.RemoveAll()
			if result.Image != nil {
				img := canvas.NewImageFromImage(result.Image)
				img.FillMode = canvas.ImageFillContain
				size := result.Image.Bounds().Size()
				height := min(float32(240), float32(size.Y))
				width := float32(120)
				img.SetMinSize(fyne.NewSize(width, height))
				slot.Add(img)
			} else {
				title := result.Title
				if title == "" {
					title = result.URL
				}
				heading := widget.NewLabelWithStyle(title, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
				heading.Wrapping = fyne.TextWrapWord
				description := widget.NewLabel(result.Description)
				description.Wrapping = fyne.TextWrapWord
				slot.Add(heading)
				if result.Description != "" {
					slot.Add(description)
				}
				if result.ImageURL != "" {
					imageSlot := container.NewVBox()
					var imageButton *widget.Button
					imageButton = flatButton("[load thumbnail]", func() { v.loadPreview(result.ImageURL, true, imageSlot, imageButton) })
					slot.Add(imageButton)
					slot.Add(imageSlot)
				}
			}
			if u, e := url.Parse(result.URL); e == nil {
				slot.Add(widget.NewHyperlink("Open original", u))
			}
			slot.Refresh()
			button.OnTapped = func() {
				slot.RemoveAll()
				button.SetText("Preview")
				button.OnTapped = func() { v.loadPreview(raw, imageLink, slot, button) }
			}
		})
	}()
}
