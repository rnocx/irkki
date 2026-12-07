package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/share"
)

type transferJob struct {
	cancel     context.CancelFunc
	popup      dialog.Dialog
	generation int
	target     string
}

func (v *view) cancelTransfers() {
	if job := v.transfer; job != nil {
		job.cancel()
		job.popup.Hide()
		v.transfer = nil
	}
	if job := v.pasteQueue; job != nil {
		job.cancel()
		job.popup.Hide()
		v.pasteQueue = nil
	}
}
func (v *view) canPost(target string, generation int) bool {
	return generation == v.generation && v.ready && v.client != nil && target != "Server" && (!isChannel(target) || v.roster.Has(target))
}

// showFilePicker opens a file dialog at 80% of the window, 640x420 at least.
// Fyne draws it inside the window and won't size it for us.
func showFilePicker(picker *dialog.FileDialog, w fyne.Window) {
	size := w.Canvas().Size()
	// Resize panics before Show.
	picker.Show()
	picker.Resize(fyne.NewSize(max(640, size.Width*0.8), max(420, size.Height*0.8)))
}
func (v *view) chooseShareFile(target string) {
	generation := v.generation
	picker := dialog.NewFileOpen(func(reader fyne.URIReadCloser, err error) {
		if err != nil {
			dialog.ShowError(err, v.w)
			return
		}
		if reader == nil {
			return
		}
		defer reader.Close()
		if reader.URI().Scheme() != "file" {
			dialog.ShowError(fmt.Errorf("choose a local file"), v.w)
			return
		}
		source, err := share.File(reader.URI().Path())
		if err != nil {
			dialog.ShowError(err, v.w)
			return
		}
		v.reviewUpload(source, target, generation)
	}, v.w)
	showFilePicker(picker, v.w)
}
func (v *view) reviewUpload(source share.Source, target string, generation int) {
	defaults := v.sharingDefaults()
	service := widget.NewSelect([]string{"Jirafeau", "Litterbox"}, nil)
	endpoint := widget.NewEntry()
	// Each service keeps its own host text, so switching back and forth does not
	// lose an edit.
	hosts := map[string]string{"Jirafeau": defaults.Jirafeau, "Litterbox": defaults.Litterbox}
	current := defaults.Service
	endpoint.SetText(hosts[current])
	expiry := widget.NewSelect(nil, nil)
	password := widget.NewPasswordEntry()
	password.SetPlaceHolder("Optional · not saved")
	info := widget.NewLabel("")
	info.Wrapping = fyne.TextWrapWord
	details := widget.NewLabel(fmt.Sprintf("File: %s\nSize: %.1f KiB\nConversation: %s", source.Name, float64(source.Size)/1024, target))
	details.Wrapping = fyne.TextWrapWord
	destination := widget.NewLabel("")
	destination.Wrapping = fyne.TextWrapWord
	form := widget.NewForm()
	refresh := func() {
		options := share.Options{Service: service.Selected, Expiry: expiry.Selected, Endpoint: strings.TrimSpace(endpoint.Text)}
		if shown, err := options.Destination(); err == nil {
			destination.SetText(shown)
		} else {
			destination.SetText(err.Error())
		}
		form.Items = []*widget.FormItem{widget.NewFormItem("Service", service), widget.NewFormItem("Destination", destination), widget.NewFormItem("Server", endpoint), widget.NewFormItem("Expiry", expiry)}
		if service.Selected == "Jirafeau" {
			form.Items = append(form.Items, widget.NewFormItem("Upload password", password))
		}
		form.Refresh()
	}
	service.OnChanged = func(name string) {
		hosts[current] = endpoint.Text
		current = name
		endpoint.SetText(hosts[name])
		if name == "Jirafeau" {
			endpoint.SetPlaceHolder("https://files.example.org")
			expiry.Options = []string{"hour", "day", "week", "month"}
			expiry.SetSelected("day")
		} else {
			endpoint.SetPlaceHolder("Blank for litterbox.catbox.moe")
			expiry.Options = []string{"1h", "12h", "24h", "72h"}
			expiry.SetSelected("24h")
		}
		expiry.Refresh()
		info.SetText("Upload stores this file on the selected service. Anyone with its link may download it. The link is not posted automatically.")
		refresh()
	}
	endpoint.OnChanged = func(string) { refresh() }
	expiry.OnChanged = func(string) { refresh() }
	service.SetSelected(defaults.Service)

	var popup dialog.Dialog
	start := flatButton("[upload]", func() {
		options := share.Options{Service: service.Selected, Expiry: expiry.Selected, UploadPassword: password.Text, Endpoint: strings.TrimSpace(endpoint.Text)}
		if options.Service != "Jirafeau" {
			options.UploadPassword = ""
		}
		if _, err := options.Destination(); err != nil {
			dialog.ShowError(err, v.w)
			return
		}
		if v.transfer != nil {
			dialog.ShowInformation("Upload in progress", "Cancel or finish the current upload first.", v.w)
			return
		}
		popup.Hide()
		v.startUpload(source, options, target, generation)
	})
	popup = dialog.NewCustom("Review file upload", "Cancel", container.NewVBox(details, form, info, start), v.w)
	popup.Resize(fyne.NewSize(620, 380))
	popup.Show()
}

// sharingDefaults returns the hosts from config.toml. A value the config leaves
// blank falls back to what older versions saved in the desktop preferences.
func (v *view) sharingDefaults() core.SharingDefaults {
	cfg, _ := core.LoadConfig()
	set := cfg.SharingOrEmpty()
	d := core.ResolveSharing(set)
	p := v.app.Preferences()
	if set.UploadService == "" {
		if name := p.String("shareService"); name == "Jirafeau" || name == "Litterbox" {
			d.Service = name
		}
	}
	if set.JirafeauServer == "" {
		if host := p.String("shareEndpoint"); host != "" {
			d.Jirafeau = host
		}
	}
	if set.PrivateBinServer == "" {
		if host := p.String("privatebinServer"); host != "" {
			d.PrivateBin = host
		}
	}
	return d
}
func (v *view) startUpload(source share.Source, options share.Options, target string, generation int) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	job := &transferJob{cancel: cancel, generation: generation, target: target}
	progress := widget.NewProgressBar()
	status := widget.NewLabel("Uploading " + source.Name)
	status.Wrapping = fyne.TextWrapWord
	job.popup = dialog.NewCustom("File upload", "Cancel upload", container.NewVBox(status, progress), v.w)
	job.popup.SetOnClosed(func() {
		cancel()
		if v.transfer == job {
			v.transfer = nil
		}
	})
	v.transfer = job
	job.popup.Resize(fyne.NewSize(440, 120))
	job.popup.Show()
	go func() {
		throttle := core.Throttle{Every: 100 * time.Millisecond}
		result, err := share.Upload(ctx, source, options, nil, func(sent, total int64) {
			if !throttle.Allow(time.Now(), sent == total) {
				return
			}
			fraction := float64(sent) / float64(total)
			fyne.Do(func() {
				if v.transfer == job {
					progress.SetValue(fraction)
					if sent == total {
						status.SetText("Upload sent · waiting for server…")
					}
				}
			})
		})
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
			v.uploadResult(result.URL, target, generation)
		})
	}()
}
func (v *view) uploadResult(link, target string, generation int, deletion ...string) {
	text := widget.NewEntry()
	text.SetText(link)
	text.Disable()
	info := widget.NewLabel("Upload complete. Copy the link or explicitly send it to " + target + ".")
	info.Wrapping = fyne.TextWrapWord
	var popup dialog.Dialog
	send := flatButton("[send link to "+target+"]", func() {
		if !v.canPost(target, generation) {
			dialog.ShowInformation("Conversation unavailable", "Copy the link instead, or reconnect and paste it into the intended conversation.", v.w)
			return
		}
		v.postLiteral(target, link, generation, func() { popup.Hide() })
	})
	if !v.canPost(target, generation) {
		send.Disable()
	}
	insert := flatButton("[insert link]", func() {
		if generation != v.generation {
			dialog.ShowInformation("Session changed", "Copy the link instead.", v.w)
			return
		}
		v.insertDraft(target, link)
		popup.Hide()
	})
	actions := container.NewHBox(flatButton("[copy link]", func() { v.w.Clipboard().SetContent(link) }), insert, send)
	if len(deletion) > 0 && deletion[0] != "" {
		actions.Add(flatButton("[copy deletion link]", func() { v.w.Clipboard().SetContent(deletion[0]) }))
	}
	popup = dialog.NewCustom("Upload complete", "Close", container.NewVBox(info, text, actions), v.w)
	popup.Resize(fyne.NewSize(680, 160))
	popup.Show()
}
func (v *view) insertDraft(target, text string) {
	target = v.canonical(target)
	existing := v.drafts[target]
	if v.target == target {
		existing = v.input.Text
	}
	combined := text
	if existing != "" {
		combined = existing + " " + text
	}
	if existing == "" {
		combined = share.LiteralDraft(combined)
	} else if strings.HasPrefix(existing, "/") && !strings.HasPrefix(existing, "//") {
		combined = "/" + combined
	}
	if v.target == target {
		v.input.setTextAtEnd(combined)
		v.w.Canvas().Focus(v.input)
	} else {
		v.drafts[target] = combined
	}
}
func (v *view) postLiteral(target, text string, generation int, success func()) {
	if !v.canPost(target, generation) {
		dialog.ShowInformation("Not connected", "Connect to the original conversation first.", v.w)
		return
	}
	nick := v.nick
	serverEcho := false
	v.perform(func(c chatClient) error {
		var err error
		serverEcho, err = c.SendChat(target, text, false)
		return err
	}, func() {
		if !serverEcho {
			v.addLine(target, chatLine{Author: nick, Text: text}, false)
		}
		if success != nil {
			success()
		}
	})
}
func (v *view) reviewPaste(raw string) {
	text, err := share.NormalizePaste(raw)
	if err != nil {
		dialog.ShowError(err, v.w)
		return
	}
	if text == "" {
		dialog.ShowInformation("Empty paste", "There is no text to paste.", v.w)
		return
	}
	target, generation := v.target, v.generation
	preview := widget.NewLabel(pastePreview(text))
	preview.TextStyle.Monospace = true
	preview.Wrapping = fyne.TextWrapWord
	count := strings.Count(text, "\n") + 1
	info := widget.NewLabel(fmt.Sprintf("%d lines · %d bytes · destination %s\nPasted slash-prefixed lines are sent as text, never as commands.", count, len(text), target))
	info.Wrapping = fyne.TextWrapWord
	messages, sendErr := share.PasteMessages(text, target)
	var popup dialog.Dialog
	sendLabel := fmt.Sprintf("[send %d messages]", len(messages))
	if sendErr != nil {
		sendLabel = "[send lines]"
	}
	send := flatButton(sendLabel, func() {
		if sendErr != nil {
			dialog.ShowError(sendErr, v.w)
			return
		}
		if !v.canPost(target, generation) {
			dialog.ShowInformation("Not connected", "Connect to the original conversation first.", v.w)
			return
		}
		if v.pasteQueue != nil {
			dialog.ShowInformation("Paste in progress", "Cancel or finish the current paste first.", v.w)
			return
		}
		popup.Hide()
		v.sendPaste(messages, target, generation)
	})
	if sendErr != nil || !v.canPost(target, generation) {
		send.Disable()
	}
	pacing := widget.NewLabel("Lines send one every 2 seconds. Cancellation stops the remaining lines.")
	pacing.Wrapping = fyne.TextWrapWord
	encrypted := flatButton("[encrypted paste]", func() { popup.Hide(); v.reviewPrivateBin(text, target, generation) })
	insertLine := flatButton("[insert one line]", func() {
		if generation != v.generation {
			dialog.ShowInformation("Session changed", "Paste again in the intended conversation.", v.w)
			return
		}
		v.insertDraft(target, share.OneLine(text))
		popup.Hide()
	})
	uploadText := flatButton("[upload text file]", func() { popup.Hide(); v.reviewUpload(share.Text("paste.txt", text), target, generation) })
	buttons := container.NewHBox(encrypted, insertLine, send, uploadText)
	if share.TooLongToInline(text) {
		// Lead with the recommended action and explain why.
		buttons = container.NewHBox(encrypted, uploadText, insertLine, send)
		pacing.SetText(share.LongPasteAdvice(text) + " " + pacing.Text)
	}
	if sendErr != nil {
		pacing.SetText(sendErr.Error() + ". You can still insert a draft or upload it.")
	}
	// A static preview keeps the reviewed data identical to the sent data.
	popup = dialog.NewCustom("Review paste", "Cancel", container.NewBorder(container.NewVBox(info, pacing), buttons, nil, nil, container.NewVScroll(preview)), v.w)
	popup.Resize(fyne.NewSize(720, 360))
	popup.Show()
}
func (v *view) sendPaste(messages []string, target string, generation int) {
	ctx, cancel := context.WithCancel(context.Background())
	job := &transferJob{cancel: cancel, generation: generation, target: target}
	client, nick := v.client, v.nick
	status := widget.NewLabel(fmt.Sprintf("Sending 0 / %d messages to %s", len(messages), target))
	progress := widget.NewProgressBar()
	job.popup = dialog.NewCustom("Sending paste", "Cancel remaining", container.NewVBox(status, progress), v.w)
	job.popup.SetOnClosed(func() {
		cancel()
		if v.pasteQueue == job {
			v.pasteQueue = nil
		}
	})
	v.pasteQueue = job
	job.popup.Show()
	go func() {
		err := core.Paste(ctx, func(f func()) { fyne.Do(f) }, core.PasteSpacing, messages,
			func() bool { return v.pasteQueue == job && v.canPost(target, generation) },
			func(line string) (bool, error) { return client.SendChat(target, line, false) },
			func(sent int, line string, echoed bool) {
				fyne.Do(func() {
					if v.pasteQueue == job {
						if !echoed {
							v.addLine(target, chatLine{Author: nick, Text: line}, false)
						}
						status.SetText(fmt.Sprintf("Sending %d / %d messages to %s", sent, len(messages), target))
						progress.SetValue(float64(sent) / float64(len(messages)))
					}
				})
			})

		fyne.Do(func() {
			if v.pasteQueue != job {
				return
			}
			v.pasteQueue = nil
			job.popup.Hide()
			cancel()
			if err != nil {
				dialog.ShowError(err, v.w)
			}
		})
	}()
}

func pastePreview(text string) string {
	runes := []rune(text)
	if len(runes) > 12000 {
		return string(runes[:12000]) + "\n… preview truncated; full text is retained"
	}
	return text
}
