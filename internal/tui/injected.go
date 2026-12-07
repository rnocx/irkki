package tui

import (
	"context"
	"github.com/rnocx/irkki/internal/injected"
	"github.com/rivo/tview"
	"os"
	"path/filepath"
	"time"
)

// importInjected offers both ways to bring an existing session into Irkki.
func (a *app) importInjected(back func(injected.ImportedSession)) {
	form := tview.NewForm()
	form.AddTextView("Import", "Irkki never sees your password. For full API integration, create an Injected API token with read, send, and manage access. You can also import an existing signed-in session.", 55, 4, false, false)
	form.AddButton("Signed-in browser", func() { a.dismiss(); a.handoffInjected(back) })
	form.AddButton("Desktop app", func() { a.dismiss(); a.importInjectedFolder(back) })
	form.AddButton("Cancel", func() { a.dismiss(); back(injected.ImportedSession{}) })
	a.modal("Import Injected session", form)
}

// handoffInjected receives the signed-in browser's session on a one-time
// loopback address and verifies it with injected-irc.com.
func (a *app) handoffInjected(back func(injected.ImportedSession)) {
	handoff, err := injected.StartHandoff()
	if err != nil {
		a.message(err.Error())
		back(injected.ImportedSession{})
		return
	}
	ctx, cancel := context.WithTimeout(a.ctx, 5*time.Minute)
	snippet := handoff.Snippet()
	form := tview.NewForm()
	form.AddTextView("Steps", "1. Open https://injected-irc.com and sign in.\n2. Open the browser console on that page (F12).\n3. Paste the snippet below and press Enter.\nIrkki verifies the session; it is saved only when you save the connection.", 62, 5, false, false)
	form.AddTextView("Snippet", tview.Escape(snippet), 62, 8, false, true)
	form.AddButton("Copy snippet", func() {
		if a.screen != nil {
			a.screen.SetClipboard([]byte(snippet))
		}
		go func() {
			copyLocal := a.clipboard
			if copyLocal == nil {
				copyLocal = localClipboard
			}
			if err := copyLocal(a.ctx, snippet); err == nil {
				a.post(func() { a.message("Snippet copied") })
			}
		}()
		a.message("Copy requested through terminal; or select the snippet text")
	})
	form.AddButton("Cancel", func() {
		cancel()
		handoff.Close()
		a.dismiss()
		back(injected.ImportedSession{})
	})
	a.modal("Sign in through your browser", form)
	a.message("Waiting for the browser snippet (5 minutes)…")
	go func() {
		session, err := handoff.Wait(ctx)
		a.post(func() {
			if ctx.Err() != nil && session.Token == "" {
				if ctx.Err() == context.DeadlineExceeded {
					a.dismiss()
					a.message(err.Error())
					back(injected.ImportedSession{})
				}
				return
			}
			cancel()
			a.dismiss()
			if err != nil {
				a.message(err.Error())
				back(injected.ImportedSession{})
				return
			}
			back(session)
		})
	}()
}

func (a *app) importInjectedFolder(back func(injected.ImportedSession)) {
	form := tview.NewForm()
	folder := tview.NewInputField().SetLabel("Injected app data folder ")
	if dir, e := os.UserConfigDir(); e == nil {
		folder.SetText(filepath.Join(dir, "injected"))
	}
	form.AddFormItem(folder).AddTextView("Import", "Reads only this app's Local Storage files and verifies the session with https://injected-irc.com. No browser profiles are searched. The token is not saved until you save the connection.", 55, 4, false, false)
	var cancel context.CancelFunc
	form.AddButton("Import", func() {
		if cancel != nil {
			cancel()
		}
		ctx, stop := context.WithTimeout(a.ctx, 30*time.Second)
		cancel = stop
		path := folder.GetText()
		a.message("Reading selected Injected storage and verifying the session…")
		go func() {
			session, err := injected.ImportSession(ctx, path)
			a.post(func() {
				if ctx.Err() != nil {
					return
				}
				stop()
				if err != nil {
					a.message(err.Error())
					return
				}
				a.dismiss()
				back(session)
			})
		}()
	}).AddButton("Cancel", func() {
		if cancel != nil {
			cancel()
		}
		a.dismiss()
		back(injected.ImportedSession{})
	})
	a.modal("Import Injected session", form)
}
