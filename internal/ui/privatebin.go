package ui

import (
	"context"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	"github.com/rnocx/irkki/internal/share"
	"time"
)

func (v *view) reviewPrivateBin(text, target string, generation int) {
	server := widget.NewEntry()
	server.SetText(v.sharingDefaults().PrivateBin)
	expiry := widget.NewSelect([]string{"5min", "10min", "1hour", "1day", "1week", "1month", "1year", "never"}, nil)
	expiry.SetSelected("1day")
	burn := widget.NewCheck("Burn after reading", nil)
	info := widget.NewLabel("Text is encrypted here. The server receives ciphertext; the key is only in the share link. Anyone with that full link can read it. Uploading does not post the link.")
	info.Wrapping = fyne.TextWrapWord
	var popup dialog.Dialog
	start := flatButton("[encrypt & upload]", func() {
		if v.transfer != nil {
			dialog.ShowInformation("Upload in progress", "Finish or cancel the existing upload.", v.w)
			return
		}
		if _, err := share.HTTPS(server.Text); err != nil {
			dialog.ShowError(err, v.w)
			return
		}
		options := share.PrivateBinOptions{Server: server.Text, Expiry: expiry.Selected, Burn: burn.Checked}
		popup.Hide()
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		job := &transferJob{cancel: cancel, generation: generation, target: target}
		progress := widget.NewProgressBarInfinite()
		job.popup = dialog.NewCustom("Encrypted paste", "Cancel", container.NewVBox(widget.NewLabel("Encrypting and uploading…"), progress), v.w)
		job.popup.SetOnClosed(func() {
			cancel()
			if v.transfer == job {
				v.transfer = nil
			}
		})
		v.transfer = job
		job.popup.Show()
		go func() {
			result, err := share.CreatePrivateBin(ctx, options, text, nil)
			fyne.Do(func() {
				if v.transfer != job {
					return
				}
				v.transfer = nil
				job.popup.Hide()
				cancel()
				if err != nil {
					dialog.ShowError(err, v.w)
					return
				}
				v.uploadResult(result.URL, target, generation, result.DeleteURL)
			})
		}()
	})
	popup = dialog.NewCustom("Encrypted PrivateBin paste · "+target, "Cancel", container.NewVBox(widget.NewForm(widget.NewFormItem("Server", server), widget.NewFormItem("Expiry", expiry)), burn, info, start), v.w)
	popup.Resize(fyne.NewSize(680, 240))
	popup.Show()
}
