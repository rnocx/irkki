package tui

import (
	"context"
	"fmt"
	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/injected"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/share"
	"os"
	"slices"
	"strings"
	"time"
)

type shareJob struct {
	cancel     context.CancelFunc
	n          *network
	target     string
	generation int
}

func (a *app) cancelShare() {
	if a.job != nil {
		a.job.cancel()
		a.job = nil
	}
	a.message("Transfer/paste cancelled; messages already sent remain sent")
}
func (a *app) startJob(n *network, target string) (context.Context, *shareJob) {
	if a.job != nil {
		a.job.cancel()
	}
	parent := a.ctx
	if n.ctx != nil {
		parent = n.ctx
	}
	ctx, cancel := context.WithTimeout(parent, 10*time.Minute)
	job := &shareJob{cancel: cancel, n: n, target: target, generation: n.generation}
	a.job = job
	return ctx, job
}
func (a *app) validDestination(s selection) bool {
	if s.n == nil || s.name == "Server" || s.n.status != "connected" {
		return false
	}
	if s.n.irc == nil && s.n.relay == nil {
		return false
	}
	if s.n.closed.Has(s.n.state.Roster, s.name) {
		return false
	}
	if s.n.relay != nil {
		if s.n.metadata[s.name].Local["type"] == "server" {
			return false
		}
		_, ok := s.n.remote[s.name]
		return ok
	}
	return true
}
func (a *app) literalSender(s selection) (func(string) error, error) { return a.chatSender(s, false) }

// chatSender sends literal chat text (never parsed as a command) to s. With
// action it sends a /me line.
func (a *app) chatSender(s selection, action bool) (func(string) error, error) {
	if !a.validDestination(s) {
		return nil, fmt.Errorf("select a connected chat buffer")
	}
	n, target := s.n, s.name
	ircClient, relayClient := n.irc, n.relay
	id := n.remote[target]
	gen := n.generation
	return func(text string) error {
		ok, err := core.OnUI(a.ctx, a.post, func() bool { return n.generation == gen && a.selectionExists(s) && a.validDestination(s) })
		if err != nil {
			return err
		}
		if !ok {
			return core.ErrDestinationGone
		}

		if strings.ContainsAny(text, "\r\n\x00") {
			return fmt.Errorf("literal messages must be single-line text")
		}
		if relayClient != nil {
			draft := share.LiteralDraft(text)
			if action {
				draft = "/me " + text
			}
			err := relayClient.Input(id, draft)
			if err == nil {
				a.post(func() { a.sentTo(s, gen) })
			}
			return err
		}
		echo, err := ircClient.SendChat(target, text, action)
		if err == nil && !echo {
			a.post(func() {
				if n.generation != gen || n.closed.Has(n.state.Roster, target) {
					return
				}
				line := "<" + n.ownNick(target) + "> " + text
				if action {
					line = "* " + n.ownNick(target) + " " + text
				}
				n.state.Buffer(target).Add(core.Entry{Text: line, At: time.Now()})
			})
		}
		if err == nil {
			a.post(func() { a.sentTo(s, gen) })
		}
		return err
	}, nil
}
func (a *app) pasteText(text string) {
	normalized, err := share.NormalizePaste(text)
	if err != nil {
		a.message(err.Error())
		return
	}
	text = normalized
	if isConsole(a.selected) {
		// A command may be pasted, but nothing that would be shared or sent.
		if strings.Contains(text, "\n") {
			a.message(consoleChat)
			return
		}
		a.input.insert(text)
		return
	}
	if path, ok := pastedImagePath(text); ok {
		a.uploadDialog(path)
		return
	}
	var client *irc.Client
	injected := false
	if n := a.selected.n; n != nil {
		client, injected = n.irc, core.IsInjectedBackend(n.profile.Backend)
	}
	if share.NeedsGuard(text, share.InlineLimit(client, injected, pasteTarget(a.selected))) {
		a.reviewPaste(text)
		return
	}
	a.input.insert(text)
}
func (a *app) reviewPaste(text string) {
	normalized, err := share.NormalizePaste(text)
	if err != nil {
		a.message(err.Error())
		return
	}
	destination := a.selected
	generation := 0
	if destination.n != nil {
		generation = destination.n.generation
	}
	form := tview.NewForm()
	preview := tview.NewTextArea().SetLabel("Review literal text ").SetSize(7, 55).SetText(normalized, false)
	form.AddFormItem(preview)
	summary := tview.NewTextView().SetWrap(true)
	shown := pasteDestination(destination)
	if destination.n != nil && a.flat(destination.n) {
		shown = clean(a.place(destination))
	}
	form.AddTextView("Destination ", shown, 50, 2, false, false)
	form.AddTextView("Review ", "", 50, 4, false, false)
	summary = form.GetFormItem(form.GetFormItemCount() - 1).(*tview.TextView)
	isInjected := destination.n != nil && core.IsInjectedBackend(destination.n.profile.Backend)
	art := false
	prepare := func() ([]string, error) {
		if art {
			return injected.ArtMessages(preview.GetText())
		}
		var client *irc.Client
		if destination.n != nil {
			client = destination.n.irc
		}
		return share.PasteMessages(preview.GetText(), share.Room(client, isInjected, pasteTarget(destination)))
	}
	updateSummary := func() {
		if strings.TrimSpace(preview.GetText()) == "" {
			summary.SetText("Type or paste text above, then choose what to do with it")
			return
		}
		messages, err := prepare()
		if err != nil {
			summary.SetText(err.Error())
			return
		}
		note := fmt.Sprintf("%d bytes · %d messages · 2 seconds apart. Slash-prefixed lines are literal text.", len(preview.GetText()), len(messages))
		if share.TooLongToInline(preview.GetText()) {
			note = share.LongPasteAdvice(preview.GetText()) + " Choose PrivateBin. " + note
		}
		if isInjected && len(messages) > 1 {
			note = injected.PasteEstimate(len(messages), core.PasteSpacing) + " Slash-prefixed lines are literal text."
			if share.TooLongToInline(preview.GetText()) {
				note += " Consider PrivateBin."
			}
		}
		if a.job != nil {
			note += " Sending replaces the active transfer."
		}
		summary.SetText(note)
	}
	if isInjected {
		form.AddCheckbox("IRC art · keep spacing and blank rows ", false, func(checked bool) { art = checked; updateSummary() })
	}
	preview.SetChangedFunc(updateSummary)
	updateSummary()
	form.AddButton("Send", func() {
		if strings.TrimSpace(preview.GetText()) == "" {
			summary.SetText("There is no text to send")
			return
		}
		messages, err := prepare()
		if err != nil {
			summary.SetText(err.Error())
			return
		}
		if destination.n == nil || destination.n.generation != generation {
			summary.SetText("Connection changed; review the paste again")
			return
		}
		if gate, ok := destination.n.relay.(interface{ APIScopeAllowed(string) bool }); isInjected && ok && !gate.APIScopeAllowed("send") {
			summary.SetText("Read-only token · send access required")
			return
		}
		send, err := a.literalSender(destination)
		if err != nil {
			summary.SetText(err.Error())
			return
		}
		a.dismiss()
		ctx, job := a.startJob(destination.n, destination.name)
		a.message(fmt.Sprintf("Sending %d literal messages to %s, spaced 2 seconds; /cancel stops", len(messages), destination.name))
		go func() {
			defer job.cancel()
			err := share.SendPaced(ctx, messages, core.PasteSpacing, send, func(count int, _ string) {
				a.post(func() {
					if a.job == job {
						a.message(fmt.Sprintf("Paste %d/%d → %s; /cancel stops", count, len(messages), destination.name))
					}
				})
			})
			a.post(func() {
				if a.job != job {
					return
				}
				a.job = nil
				if err != nil {
					a.message(err.Error())
				} else {
					a.message("Paste sent")
				}
			})
		}()
	}).AddButton("One line", func() {
		if destination.n != nil && !a.selectionExists(destination) {
			summary.SetText("The original buffer was closed; cancel and choose another buffer")
			return
		}
		value := share.OneLine(preview.GetText())
		a.dismiss()
		if destination.n != nil && destination != a.selected {
			a.selectBuffer(destination)
		}
		a.input.insert(value)
		if !strings.HasPrefix(a.input.GetText(), "//") {
			a.input.SetText(share.LiteralDraft(a.input.GetText()))
		}
	}).AddButton("PrivateBin", func() {
		value := preview.GetText()
		if strings.TrimSpace(value) == "" {
			summary.SetText("There is no text to paste")
			return
		}
		a.dismiss()
		a.privateBinDialog(value, destination)
	}).AddButton("Upload file", func() {
		value := preview.GetText()
		if strings.TrimSpace(value) == "" {
			summary.SetText("There is no text to upload")
			return
		}
		a.dismiss()
		a.uploadSettings(share.Text("paste.txt", value), destination, generation, nil)
	}).AddButton("Cancel", a.dismiss)
	a.modal("Paste: review before anything is sent", form)
	if share.TooLongToInline(normalized) {
		// Suggest the link: focus lands on PrivateBin so Enter creates it.
		form.SetFocus(form.GetFormItemCount() + form.GetButtonIndex("PrivateBin"))
		a.ui.SetFocus(form)
	}
}
func (a *app) uploadDialog(path string) {
	if isConsole(a.selected) || a.selected.n.isHostWindow(a.selected.name) {
		a.message(consoleChat)
		return
	}
	destination := a.selected
	generation := 0
	if destination.n != nil {
		generation = destination.n.generation
	}
	a.uploadForm(nil, path, destination, generation)
}

// uploadSettings uploads text or another in-memory source (the paste dialog's
// "Upload file" button).
func (a *app) uploadSettings(source share.Source, destination selection, generation int, _ func()) {
	a.uploadForm(&source, "", destination, generation)
}

// uploadForm asks where to upload, starting from the hosts in the sharing
// settings, then shows the exact destination for confirmation. With a nil source it also
// asks for the file path.
func (a *app) uploadForm(preset *share.Source, path string, destination selection, generation int) {
	form := tview.NewForm()
	var file *tview.InputField
	if preset == nil {
		file = tview.NewInputField().SetLabel("File path ").SetText(path)
		form.AddFormItem(file)
	}
	defaults := core.CurrentSharing()
	services := []string{"Jirafeau", "Litterbox"}
	service := tview.NewDropDown().SetLabel("Service ").SetOptions(services, nil)
	// Each service keeps its own host text, so switching back and forth does not
	// lose an edit.
	hosts := map[string]string{"Jirafeau": defaults.Jirafeau, "Litterbox": defaults.Litterbox}
	current := defaults.Service
	server := tview.NewInputField().SetLabel("Server ").SetText(hosts[current])
	expiry := tview.NewDropDown().SetLabel("Expires ")
	password := tview.NewInputField().SetLabel("Password ").SetPlaceholder("optional").SetMaskCharacter('*')
	expiryChoices := map[string][]string{"Jirafeau": {"hour", "day", "week", "month"}, "Litterbox": {"1h", "12h", "24h", "72h"}}
	setExpiry := func(name string) {
		choices := expiryChoices[name]
		expiry.SetOptions(choices, nil)
		for i, c := range choices {
			if c == share.DefaultExpiry(name) {
				expiry.SetCurrentOption(i)
			}
		}
	}
	choose := func(name string) {
		hosts[current] = server.GetText()
		current = name
		server.SetText(hosts[name])
		setExpiry(name)
		// Only Jirafeau takes an upload password. A blank Litterbox server means
		// the official one.
		password.SetDisabled(name != "Jirafeau")
		if name == "Litterbox" {
			server.SetPlaceholder(share.LitterboxEndpoint)
		} else {
			server.SetPlaceholder("")
		}
	}
	choose(current)
	service.SetCurrentOption(slices.Index(services, current))
	service.SetSelectedFunc(func(name string, _ int) { choose(name) })
	for _, item := range []tview.FormItem{service, server, expiry, password} {
		form.AddFormItem(item)
	}
	title := "Upload file (up to 32 MiB)"
	if preset != nil {
		title = "Upload pasted text as a file"
	}
	if file != nil {
		form.AddButton("Browse…", func() {
			back := func() { a.modal(title, form) }
			a.filePicker(file.GetText(), func(path string) { file.SetText(path); back() }, back)
		})
	}
	form.AddButton("Review file", func() {
		var source share.Source
		if preset != nil {
			source = *preset
		} else {
			path, err := filePathInput(file.GetText())
			if err != nil {
				a.message(err.Error())
				return
			}
			if source, err = share.File(path); err != nil {
				a.message(err.Error())
				return
			}
		}
		_, selected := service.GetCurrentOption()
		_, chosenExpiry := expiry.GetCurrentOption()
		options := share.Options{Service: selected, Expiry: chosenExpiry, UploadPassword: password.GetText()}
		options.Endpoint = strings.TrimSpace(server.GetText())
		endpoint, err := options.Destination()
		if err != nil {
			a.message(err.Error())
			return
		}
		review := tview.NewForm()
		review.AddTextView("File", fmt.Sprintf("%s, %.1f KiB", clean(source.Name), float64(source.Size)/1024), 55, 2, false, false).AddTextView("Destination", endpoint, 55, 2, false, false).AddTextView("Privacy", "The file is uploaded to this service. Anyone with the resulting link may download it. The link will not be posted automatically.", 55, 3, false, false)
		review.AddButton("Upload", func() {
			a.dismiss()
			if destination.n == nil {
				a.message("Choose a chat buffer first")
				return
			}
			a.runUpload(source, options, destination, generation)
		}).AddButton("Back", func() { a.dismiss(); a.modal(title, form) }).AddButton("Cancel", a.dismiss)
		a.dismiss()
		a.modal("Confirm upload", review)
	}).AddButton("Cancel", a.dismiss)
	a.modal(title, form)
}

func (a *app) runUpload(source share.Source, options share.Options, destination selection, generation int) {
	ctx, job := a.startJob(destination.n, destination.name)
	a.message("Uploading; /cancel stops")
	go func() {
		defer job.cancel()
		throttle := core.Throttle{Every: 200 * time.Millisecond}
		result, err := share.Upload(ctx, source, options, nil, func(sent, total int64) {
			if !throttle.Allow(time.Now(), sent >= total) {
				return
			}
			a.post(func() {
				if a.job == job {
					a.message(fmt.Sprintf("Uploading %d%%; /cancel stops", sent*100/max(total, 1)))
				}
			})
		})
		a.post(func() {
			if a.job != job {
				return
			}
			a.job = nil
			if err != nil {
				a.message(err.Error())
				return
			}
			a.shareResult(destination, generation, result.URL, "")
		})
	}()
}
func (a *app) privateBinDialog(text string, destination selection) {
	generation := 0
	if destination.n != nil {
		generation = destination.n.generation
	}
	if _, err := share.NormalizePaste(text); err != nil {
		a.message(err.Error())
		return
	}
	form := tview.NewForm()
	server := tview.NewInputField().SetLabel("PrivateBin HTTPS URL ").SetText(core.CurrentSharing().PrivateBin)
	expiry := tview.NewDropDown().SetLabel("Expiry ").SetOptions([]string{"5min", "10min", "1hour", "1day", "1week", "1month"}, nil).SetCurrentOption(3)
	burn := tview.NewCheckbox().SetLabel("Burn after reading ")
	form.AddFormItem(server).AddFormItem(expiry).AddFormItem(burn).AddTextView("Privacy", "Text is encrypted before uploading. The decryption key stays in the link fragment. Creating a paste uploads it; links are reviewed before posting.", 55, 4, false, false)
	form.AddButton("Create encrypted paste", func() {
		if _, err := share.HTTPS(server.GetText()); err != nil {
			a.message(err.Error())
			return
		}
		if destination.n == nil {
			a.message("Choose a chat buffer first")
			return
		}
		_, expires := expiry.GetCurrentOption()
		options := share.PrivateBinOptions{Server: server.GetText(), Expiry: expires, Burn: burn.IsChecked()}
		a.dismiss()
		ctx, job := a.startJob(destination.n, destination.name)
		a.message("Creating encrypted paste; /cancel stops")
		go func() {
			defer job.cancel()
			result, err := share.CreatePrivateBin(ctx, options, text, nil)
			a.post(func() {
				if a.job != job {
					return
				}
				a.job = nil
				if err != nil {
					a.message(err.Error())
					return
				}
				a.shareResult(destination, generation, result.URL, result.DeleteURL)
			})
		}()
	}).AddButton("Cancel", a.dismiss)
	a.modal("PrivateBin", form)
}
func (a *app) shareResult(destination selection, generation int, url, deleteURL string) {
	form := tview.NewForm()
	form.AddInputField("Link", url, 55, nil, nil)
	if deleteURL != "" {
		form.AddInputField("Deletion link", deleteURL, 55, nil, nil)
	}
	form.AddButton("Put link in draft", func() {
		if !a.selectionExists(destination) {
			a.message("The original buffer was closed; copy the link instead")
			return
		}
		a.dismiss()
		a.selectBuffer(destination)
		a.input.SetText(url)
	}).AddButton("Post link", func() {
		if destination.n == nil || generation != destination.n.generation {
			a.message("Connection changed; copy the link instead")
			return
		}
		send, err := a.literalSender(destination)
		if err != nil {
			a.message(err.Error())
			return
		}
		a.dismiss()
		go func() {
			if err := send(url); err != nil {
				a.post(func() { a.message(err.Error()) })
			}
		}()
	}).AddButton("Close", a.dismiss)
	a.modal("Sharing result (select link text to copy in your terminal)", form)
}
func (a *app) sharingCommand(text string) bool {
	switch {
	case text == "/cancel":
		a.cancelShare()
		return true
	case text == "/upload" || strings.HasPrefix(text, "/upload "):
		a.uploadDialog(strings.TrimSpace(strings.TrimPrefix(text, "/upload")))
		return true
	case text == "/paste" || strings.HasPrefix(text, "/paste "):
		a.reviewPaste(a.pasteArgument(strings.TrimSpace(strings.TrimPrefix(text, "/paste"))))
		return true
	}
	return false
}

// pasteArgument resolves "/paste <arg>": an existing text file is read, other
// text is pasted as typed, and nothing opens an empty editor to type or paste
// into.
func (a *app) pasteArgument(arg string) string {
	if arg == "" {
		return ""
	}
	if path, err := filePathInput(arg); err == nil {
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			text, err := share.ReadTextFile(path)
			if err != nil {
				a.message(err.Error())
				return ""
			}
			return text
		}
	}
	return arg
}

func (a *app) selectionExists(s selection) bool {
	for _, n := range a.networks {
		if n == s.n {
			for _, b := range n.state.Buffers {
				if n.state.Roster.Same(b.Name, s.name) {
					return true
				}
			}
		}
	}
	return false
}

func pasteTarget(s selection) string {
	if s.n != nil {
		if channel := s.n.metadata[s.name].Local["channel"]; channel != "" {
			return channel
		}
	}
	return s.name
}
func pasteDestination(s selection) string {
	if s.n == nil {
		return "No chat selected"
	}
	return clean(s.n.displayName() + " / " + s.n.bufferPath(s.name))
}
