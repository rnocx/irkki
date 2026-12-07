package ui

import (
	"context"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	"github.com/rnocx/irkki/internal/injected"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

// importInjected offers both ways to bring an existing session into Irkki.
func (v *view) importInjected(fill func(injected.ImportedSession)) {
	var choice dialog.Dialog
	browser := flatButton("[from my signed-in browser]", func() { choice.Hide(); v.handoffInjected(fill) })
	app := flatButton("[from the Injected desktop app]", func() { choice.Hide(); v.importInjectedFolder(fill) })
	info := widget.NewLabel("Irkki never sees your password. For full API integration, create an Injected API token with read, send, and manage access. You can also import an existing signed-in session.")
	info.Wrapping = fyne.TextWrapWord
	choice = dialog.NewCustom("Import Injected session", "Cancel", container.NewVBox(info, browser, app), v.w)
	choice.Resize(fyne.NewSize(560, 220))
	choice.Show()
}

// handoffInjected receives the signed-in browser's session on a one-time
// loopback address and verifies it with injected-irc.com.
func (v *view) handoffInjected(fill func(injected.ImportedSession)) {
	handoff, err := injected.StartHandoff()
	if err != nil {
		dialog.ShowError(err, v.w)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	snippet := handoff.Snippet()
	steps := widget.NewLabel("1. Open injected-irc.com and sign in.\n2. Open the browser console (F12 or Cmd/Ctrl+Shift+J) on that page.\n3. Paste the copied snippet and press Enter.\nIrkki verifies the session with injected-irc.com; it is not saved until you save the connection.")
	steps.Wrapping = fyne.TextWrapWord
	entry := widget.NewEntry()
	entry.SetText(snippet)
	entry.Disable()
	open := flatButton("[open injected-irc.com]", func() {
		if u, err := url.Parse("https://injected-irc.com"); err == nil {
			v.app.OpenURL(u)
		}
	})
	copyButton := flatButton("[copy snippet]", func() { v.w.Clipboard().SetContent(snippet) })
	progress := dialog.NewCustom("Sign in through your browser", "Cancel", container.NewVBox(steps, entry, container.NewHBox(open, copyButton)), v.w)
	progress.SetOnClosed(func() { cancel(); handoff.Close() })
	progress.Resize(fyne.NewSize(640, 300))
	progress.Show()
	v.w.Clipboard().SetContent(snippet)
	go func() {
		session, err := handoff.Wait(ctx)
		fyne.Do(func() {
			if ctx.Err() != nil && err != nil && session.Token == "" {
				// Cancelled or timed out while the dialog is still open.
				progress.Hide()
				if ctx.Err() == context.DeadlineExceeded {
					dialog.ShowError(err, v.w)
				}
				return
			}
			progress.Hide()
			cancel()
			if err != nil {
				dialog.ShowError(err, v.w)
				return
			}
			fill(session)
			dialog.ShowInformation("Injected session imported", "Account: "+session.Username+"\nEnable keychain storage if you want Irkki to remember the token.", v.w)
		})
	}()
}

func (v *view) importInjectedFolder(fill func(injected.ImportedSession)) {
	folder := widget.NewEntry()
	if dir, e := os.UserConfigDir(); e == nil {
		folder.SetText(filepath.Join(dir, "injected"))
	}
	form := dialog.NewForm("Import Injected session", "Import", "Cancel", []*widget.FormItem{widget.NewFormItem("Injected app data folder", folder)}, func(ok bool) {
		if !ok {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		progress := dialog.NewCustom("Verifying Injected session", "Cancel", widget.NewLabel("Reading the selected app's Local Storage and verifying with injected-irc.com.\nNo browser profiles are searched; the token is not saved yet."), v.w)
		progress.SetOnClosed(cancel)
		progress.Show()
		path := folder.Text
		go func() {
			session, err := injected.ImportSession(ctx, path)
			fyne.Do(func() {
				if ctx.Err() != nil {
					return
				}
				progress.Hide()
				cancel()
				if err != nil {
					dialog.ShowError(err, v.w)
					return
				}
				fill(session)
				dialog.ShowInformation("Injected session imported", "Account: "+session.Username+"\nEnable keychain storage if you want Irkki to remember the token.", v.w)
			})
		}()
	}, v.w)
	form.Resize(fyne.NewSize(640, 240))
	form.Show()
}
