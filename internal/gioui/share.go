//go:build cgo && !ci

package gioui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/x/explorer"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/injected"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/session"
	"github.com/rnocx/irkki/internal/share"
)

// Pasting and sharing. The paste guard, the file upload review and the
// encrypted-paste review mirror the earlier Fyne client and reuse
// internal/share and core.Paste; only the dialogs are new.

// shareTarget is the conversation a share was started in. Everything that
// completes later checks it is still the same connection before posting.
type shareTarget struct {
	n    *network
	name string
	gen  int
	// A relay network's connection and chat can change under the same name.
	client session.Client
	bound  relay.ID
}

func (a *App) here() (shareTarget, bool) {
	n, _ := a.currentBuffer()
	if n == nil {
		return shareTarget{}, false
	}
	return a.targetFor(n, a.sel.name), true
}

// targetFor is the chat a name stands for now. Caller holds the lock.
func (a *App) targetFor(n *network, name string) shareTarget {
	t := shareTarget{n: n, name: name, gen: n.Gen}
	if n.Guest() {
		t.client, t.bound = n.Client, n.GuestBinding(name)
	}
	return t
}

// same reports whether a relay target still means what it did.
func (t shareTarget) same() bool {
	return !t.n.Guest() || t.n.Client == t.client && (t.bound == 0 || t.n.GuestBinding(t.name) == t.bound)
}

func (t shareTarget) label() string { return t.name + " on " + t.n.Label() }

func (a *App) canPost(t shareTarget) bool {
	return t.n != nil && t.n.Gen == t.gen && t.n.Ready && !t.n.InjectedReadOnly() && t.n.Client != nil && t.name != "Server" && !t.n.IsHostWindow(t.name) &&
		(!isChannel(t.name) || t.n.State.Roster.Has(t.name)) && t.same()
}

// transferJob is a running upload or paced paste.
type transferJob struct {
	cancel context.CancelFunc
	dlg    *dialogState
}

func (a *App) stopJob(j **transferJob) {
	if *j != nil {
		(*j).cancel()
		if a.dlg == (*j).dlg {
			a.dlg = nil
		}
		*j = nil
	}
}

// copyText asks the next frame to put text on the clipboard.
func (a *App) copyText(s string) { a.clipOut = s }

// ---- paste ---------------------------------------------------------------

// requestPaste asks for the clipboard; the text arrives as a DataEvent.
func (a *App) requestPaste() { a.pasteWanted = true }

// pasteEvents runs every frame: it asks for the clipboard when wanted and
// handles what comes back.
func (a *App) pasteEvents(gtx layout.Context) {
	if a.clipOut != "" {
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(a.clipOut))})
		a.clipOut = ""
	}
	if a.pasteWanted {
		a.pasteWanted = false
		gtx.Execute(clipboard.ReadCmd{Tag: &a.pasteTag})
	}
	for {
		ev, ok := gtx.Event(transfer.TargetFilter{Target: &a.pasteTag, Type: "application/text"})
		if !ok {
			return
		}
		de, ok := ev.(transfer.DataEvent)
		if !ok {
			continue
		}
		r := de.Open()
		data, _ := io.ReadAll(io.LimitReader(r, share.MaxPasteBytes+2))
		r.Close()
		a.onPaste(string(data))
	}
}

// onPaste is the text of a Ctrl+V. Plain single lines go into the input as
// usual; multi-line, long or slash-prefixed text is reviewed first.
func (a *App) onPaste(raw string) {
	text := strings.TrimRight(raw, "\r\n")
	if a.onConsole() && !a.overlayOpen() {
		a.pasteForce = false
		if strings.Contains(text, "\n") {
			a.localNotice(consoleChat)
			return
		}
		a.input.Insert(text)
		return
	}
	if a.overlayOpen() || a.sel.net == nil {
		return
	}
	if strings.Contains(text, "\n") && a.inHostWindow() {
		a.refuseInHostWindow(a.sel.net, a.sel.name)
		return
	}
	t, _ := a.here()
	force := a.pasteForce
	a.pasteForce = false
	if force || len(raw) > share.MaxPasteBytes || share.NeedsGuard(text, pasteLimit(t)) {
		a.reviewPaste(raw)
		return
	}
	a.input.Insert(text)
}

// pasteLimit is the longest line that goes into the input box for t.
func pasteLimit(t shareTarget) int {
	if t.n == nil {
		return share.InlineBytes
	}
	return share.InlineLimit(t.n.IRC, core.IsInjectedBackend(t.n.Profile.Backend), t.name)
}

// pasteCommand handles /paste [text or file path].
func (a *App) pasteCommand(arg string) {
	arg = strings.TrimSpace(arg)
	switch {
	case arg == "":
		a.requestPaste()
		a.pasteForce = true
		return
	}
	if info, err := os.Stat(arg); err == nil && info.Mode().IsRegular() {
		text, err := share.ReadTextFile(arg)
		if err != nil {
			a.localNotice(err.Error())
			return
		}
		arg = text
	}
	a.reviewPaste(arg)
}

func (a *App) reviewPaste(raw string) {
	t, ok := a.here()
	if !ok {
		a.localNotice("Select a conversation first.")
		return
	}
	if a.refuseInHostWindow(t.n, t.name) {
		return
	}
	text, err := share.NormalizePaste(raw)
	if err != nil {
		a.showNotice("Paste", err.Error())
		return
	}
	if strings.TrimSpace(text) == "" {
		a.showNotice("Empty paste", "There is no text to paste.")
		return
	}
	lines := strings.Count(strings.TrimSuffix(text, "\n"), "\n") + 1
	messages, sendErr := share.PasteMessages(text, share.Room(t.n.IRC, core.IsInjectedBackend(t.n.Profile.Backend), t.name))
	d := &dialogState{title: "Review paste", width: 720,
		preview: pastePreview(text),
		paras:   []string{fmt.Sprintf("%d lines · %d bytes · destination %s\nPasted slash-prefixed lines are sent as text, never as commands.", lines, len(text), t.label())}}
	advice := "Lines send one every 2 seconds. Cancelling stops the remaining lines."
	if share.TooLongToInline(text) {
		advice = share.LongPasteAdvice(text) + " " + advice
	}
	if sendErr != nil {
		advice = sendErr.Error() + ". You can still insert a draft or upload it."
	}
	d.paras = append(d.paras, advice)
	d.err = ""
	sendLabel := fmt.Sprintf("Send as %d lines", len(messages))
	if len(messages) == 1 {
		sendLabel = "Send"
	}
	send := &dlgAction{label: sendLabel, primary: true, disabled: sendErr != nil || !a.canPost(t), run: func() {
		if sendErr != nil || !a.canPost(t) {
			return
		}
		if a.pasteJob != nil {
			d.err = "Cancel or finish the current paste first."
			return
		}
		a.closeDialog()
		a.sendPaste(messages, t)
	}}
	join := &dlgAction{label: "Join into one line", run: func() {
		if t.n.Gen != t.gen {
			d.err = "The connection changed. Paste again in the intended conversation."
			return
		}
		if !a.insertDraft(t, share.OneLine(text)) {
			d.err = chatChanged
			return
		}
		a.closeDialog()
	}}
	bin := &dlgAction{label: "PrivateBin…", run: func() { a.reviewPrivateBin(text, t) }}
	file := &dlgAction{label: "Upload as file…", run: func() { a.reviewUpload(share.Text("paste.txt", text), t) }}
	cancel := &dlgAction{label: "Cancel", run: a.closeDialog}
	d.actions = []*dlgAction{cancel, join, file, bin, send}
	if t.n.InjectedGroup() || core.IsInjectedBackend(t.n.Profile.Backend) {
		art := new(widget.Bool)
		d.rows = []*dlgRow{{check: art, text: "IRC art · keep spaces and blank rows, never split a row"}}
		normal, normalErr := messages, sendErr
		previous := false
		d.refresh = func() {
			if art.Value != previous {
				previous = art.Value
				messages, sendErr = normal, normalErr
				if art.Value {
					messages, sendErr = injected.ArtMessages(text)
				}
			}
			send.disabled = sendErr != nil || !a.canPost(t)
			send.label = fmt.Sprintf("Send %d", len(messages))
			d.paras[1] = advice
			if art.Value {
				d.paras[1] = "One message per row, 2 seconds apart."
			}
			if sendErr != nil {
				d.paras[1] = sendErr.Error()
				send.label = "Send"
			} else if len(messages) > 1 {
				d.paras[1] += " " + injected.PasteEstimate(len(messages), core.PasteSpacing)
			} else {
				send.label = "Send"
			}
			if t.n.InjectedReadOnly() {
				d.paras[1] = "Read-only token · send access required."
			}
		}
		d.refresh()
	}
	if share.TooLongToInline(text) {
		// Lead with the recommended action.
		send.primary, bin.primary = false, true
	}
	a.openDialog(d)
}

func pastePreview(text string) string {
	r := []rune(text)
	if len(r) > 12000 {
		return string(r[:12000]) + "\n… preview truncated; the full text is kept"
	}
	return text
}

const chatChanged = "The chat changed on the host. Start again in the intended conversation."

// insertDraft appends text to the draft of the conversation the share started
// in, unless a relay host has since given that name to another chat.
func (a *App) insertDraft(t shareTarget, text string) bool {
	if !t.same() {
		return false
	}
	same := a.sel.net == t.n && t.n.State.Roster.Same(a.sel.name, t.name)
	existing := a.input.Text()
	if !same {
		existing = t.n.view(t.name).draft
	}
	// A draft that starts with / must stay text, never become a command.
	combined := share.LiteralDraft(text)
	if existing != "" {
		combined = existing + " " + text
	}
	if same {
		a.input.SetText(combined)
		end := len([]rune(combined))
		a.input.SetCaret(end, end)
		a.wantFocus = true
	} else {
		t.n.view(t.name).draft = combined
	}
	return true
}

// pasteSpacing is overridden by tests.
func (a *App) spacing() time.Duration {
	if a.pasteSpacing > 0 {
		return a.pasteSpacing
	}
	return core.PasteSpacing
}

func (a *App) sendPaste(messages []string, t shareTarget) {
	// A relay refuses some lines, so all are checked before the first goes.
	if t.n.Guest() {
		var ok bool
		if messages, ok = relayLines(messages); !ok {
			a.showNotice("Paste not sent", "A relay can't send a line that starts with a slash or holds colour or control codes. Nothing was sent.")
			t.n.view(t.name).history = append(t.n.view(t.name).history, share.LiteralDraft(strings.Join(messages, "\n")))
			return
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	job := &transferJob{cancel: cancel}
	d := &dialogState{title: "Sending paste", showProgress: true, width: 440,
		paras: []string{fmt.Sprintf("Sending 0 / %d messages to %s", len(messages), t.label())}}
	d.actions = []*dlgAction{{label: "Cancel remaining", run: func() { a.stopJob(&a.pasteJob) }}}
	d.onClose = d.actions[0].run
	job.dlg = d
	a.pasteJob = job
	a.openDialog(d)
	client, nick := t.n.Client, t.n.State.Nick
	send := func(line string) (bool, error) { return client.SendChat(t.name, line, false) }
	// A relay chat is fixed now: lines must not follow its name to another one.
	if t.n.Guest() {
		bound, err := t.n.GuestSender(t.name, t.bound)
		send = func(line string) (bool, error) {
			if err != nil {
				return true, err
			}
			return true, bound(line)
		}
	}
	go func() {
		err := core.Paste(ctx, func(f func()) { a.update(f) }, a.spacing(), messages,
			func() bool { return a.pasteJob == job && a.canPost(t) },
			send,
			func(sent int, line string, echoed bool) {
				a.update(func() {
					if a.pasteJob != job {
						return
					}
					if !echoed {
						t.n.State.Buffer(t.name).Add(core.Entry{Text: "<" + nick + "> " + line, At: time.Now()})
					}
					d.paras[0] = fmt.Sprintf("Sending %d / %d messages to %s", sent, len(messages), t.label())
					d.progress = float32(sent) / float32(len(messages))
				})
			})
		a.update(func() {
			if a.pasteJob != job {
				return
			}
			a.stopJob(&a.pasteJob)
			if err != nil && !errors.Is(err, context.Canceled) {
				a.showNotice("Paste stopped", err.Error())
			}
		})
	}()
}

// ---- PrivateBin ------------------------------------------------------------

var privateBinExpiry = []string{"5min", "10min", "1hour", "1day", "1week", "1month", "1year", "never"}

func (a *App) sharingDefaults() core.SharingDefaults { return core.CurrentSharing() }

func (a *App) reviewPrivateBin(text string, t shareTarget) {
	if a.refuseInHostWindow(t.n, t.name) {
		return
	}
	server := textRow("Server", "https://privatebin.example.org", false, a.sharingDefaults().PrivateBin)
	expiry := &dlgRow{label: "Expires", choices: privateBinExpiry, sel: 3}
	burn := &dlgRow{check: new(widget.Bool), text: "Burn after reading"}
	d := &dialogState{title: "Encrypted paste", width: 640, rows: []*dlgRow{server, expiry, burn},
		paras: []string{"The text is encrypted here. The server receives ciphertext; the key is only in the share link, and anyone with the full link can read it. Uploading does not post the link."}}
	d.actions = []*dlgAction{
		{label: "Cancel", run: a.closeDialog},
		{label: "Encrypt & upload", primary: true, run: func() {
			if _, err := share.HTTPS(server.ed.Text()); err != nil {
				d.err = err.Error()
				return
			}
			if a.transfer != nil {
				d.err = "Finish or cancel the upload in progress first."
				return
			}
			opts := share.PrivateBinOptions{Server: strings.TrimSpace(server.ed.Text()), Expiry: privateBinExpiry[expiry.sel], Burn: burn.check.Value}
			a.startPrivateBin(text, opts, t)
		}},
	}
	a.openDialog(d)
}

func (a *App) startPrivateBin(text string, opts share.PrivateBinOptions, t shareTarget) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	job := &transferJob{cancel: cancel}
	d := &dialogState{title: "Encrypted paste", width: 440, paras: []string{"Encrypting and uploading…"}}
	d.actions = []*dlgAction{{label: "Cancel", run: func() { a.stopJob(&a.transfer) }}}
	d.onClose = d.actions[0].run
	job.dlg = d
	a.transfer = job
	a.openDialog(d)
	client := a.http
	go func() {
		res, err := share.CreatePrivateBin(ctx, opts, text, client)
		a.update(func() {
			if a.transfer != job {
				return
			}
			a.stopJob(&a.transfer)
			if err != nil {
				a.showNotice("Encrypted paste failed", err.Error())
				return
			}
			a.uploadResult(res.URL, t, res.DeleteURL)
		})
	}()
}

// ---- file upload ------------------------------------------------------------

// shareCommand handles /share [path].
func (a *App) shareCommand(arg string) {
	t, ok := a.here()
	if !ok || t.name == "Server" {
		a.localNotice("Select a channel or conversation first.")
		return
	}
	if arg = strings.TrimSpace(arg); arg == "" {
		a.chooseShareFile()
		return
	}
	src, err := share.File(arg)
	if err != nil {
		a.localNotice(err.Error())
		return
	}
	a.reviewUpload(src, t)
}

// chooseShareFile opens the system file picker for the conversation on screen.
func (a *App) chooseShareFile() {
	if a.refuseInHostWindow(a.sel.net, a.sel.name) {
		return
	}
	t, ok := a.here()
	if !ok || t.name == "Server" {
		a.localNotice("Select a channel or conversation first.")
		return
	}
	if a.expl == nil {
		a.showNotice("File picker unavailable", "The system file picker could not be started. Use /share path/to/file instead.")
		return
	}
	expl := a.expl
	go func() {
		rc, err := expl.ChooseFile()
		var src share.Source
		var cleanup func()
		if err == nil {
			src, cleanup, err = sourceOf(rc)
		}
		a.update(func() {
			switch {
			case errors.Is(err, explorer.ErrUserDecline):
			case err != nil:
				a.showNotice("Cannot share that file", err.Error())
			default:
				a.pickedCleanup = cleanup
				a.reviewUpload(src, t)
			}
		})
	}()
}

// sourceOf turns what the picker returned into an upload source. A real file
// is used in place; anything else (some platforms hand over a stream) is copied
// to a temporary file first, within the upload size limit.
func sourceOf(rc io.ReadCloser) (share.Source, func(), error) {
	defer rc.Close()
	name := ""
	if f, ok := rc.(interface{ Name() string }); ok {
		name = f.Name()
		if src, err := share.File(name); err == nil {
			return src, nil, nil
		}
	}
	tmp, err := os.CreateTemp("", "irkki-share-*")
	if err != nil {
		return share.Source{}, nil, err
	}
	cleanup := func() { _ = os.Remove(tmp.Name()) }
	if _, err := io.Copy(tmp, io.LimitReader(rc, share.MaxSize+1)); err != nil {
		tmp.Close()
		cleanup()
		return share.Source{}, nil, err
	}
	tmp.Close()
	src, err := share.File(tmp.Name())
	if err != nil {
		cleanup()
		return share.Source{}, nil, err
	}
	src.Name = "upload"
	if name != "" {
		src.Name = baseName(name)
	}
	return src, cleanup, nil
}

func baseName(p string) string {
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		return p[i+1:]
	}
	return p
}

var (
	jirafeauExpiry  = []string{"hour", "day", "week", "month"}
	litterboxExpiry = []string{"1h", "12h", "24h", "72h"}
	uploadServices  = []string{"Jirafeau", "Litterbox"}
)

func (a *App) reviewUpload(src share.Source, t shareTarget) {
	if a.refuseInHostWindow(t.n, t.name) {
		return
	}
	defaults := a.sharingDefaults()
	hosts := map[string]string{"Jirafeau": defaults.Jirafeau, "Litterbox": defaults.Litterbox}
	svc := 0
	if defaults.Service == "Litterbox" {
		svc = 1
	}
	service := &dlgRow{label: "Service", choices: uploadServices, sel: svc}
	server := textRow("Server", "", false, hosts[uploadServices[svc]])
	expiry := &dlgRow{label: "Expires"}
	password := textRow("Upload password", "optional · not saved", true, "")
	d := &dialogState{title: "Review file upload", width: 680,
		paras: []string{fmt.Sprintf("File: %s · %.1f KiB\nConversation: %s", src.Name, float64(src.Size)/1024, t.label()), "", "Upload stores this file on the selected service. Anyone with its link may download it. The link is not posted automatically."}}
	current := uploadServices[svc]
	setService := func(i int) {
		hosts[current] = server.ed.Text()
		current = uploadServices[i]
		server.ed.SetText(hosts[current])
		if current == "Jirafeau" {
			server.hint = "https://files.example.org"
			expiry.choices, expiry.sel = jirafeauExpiry, 1
			d.rows = []*dlgRow{service, server, expiry, password}
		} else {
			server.hint = "blank for litterbox.catbox.moe"
			expiry.choices, expiry.sel = litterboxExpiry, 2
			d.rows = []*dlgRow{service, server, expiry}
		}
	}
	service.onPick = setService
	d.rows = []*dlgRow{service, server, expiry, password}
	setService(svc)
	options := func() share.Options {
		o := share.Options{Service: current, Expiry: expiry.choices[expiry.sel], Endpoint: strings.TrimSpace(server.ed.Text()), UploadPassword: password.ed.Text()}
		if o.Service != "Jirafeau" {
			o.UploadPassword = ""
		}
		return o
	}
	d.refresh = func() {
		if shown, err := options().Destination(); err == nil {
			d.paras[1] = "Destination: " + shown
		} else {
			d.paras[1] = err.Error()
		}
	}
	d.actions = []*dlgAction{
		{label: "Cancel", run: func() { a.closeDialog(); a.dropPicked() }},
		{label: "Upload", primary: true, run: func() {
			o := options()
			if _, err := o.Destination(); err != nil {
				d.err = err.Error()
				return
			}
			if a.transfer != nil {
				d.err = "Cancel or finish the current upload first."
				return
			}
			a.startUpload(src, o, t)
		}},
	}
	d.onClose = a.dropPicked
	a.openDialog(d)
}

func (a *App) dropPicked() {
	if a.pickedCleanup != nil {
		a.pickedCleanup()
		a.pickedCleanup = nil
	}
}

func (a *App) startUpload(src share.Source, o share.Options, t shareTarget) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	job := &transferJob{cancel: cancel}
	d := &dialogState{title: "File upload", width: 440, showProgress: true, paras: []string{"Uploading " + src.Name}}
	d.actions = []*dlgAction{{label: "Cancel upload", run: func() { a.stopJob(&a.transfer); a.dropPicked() }}}
	d.onClose = d.actions[0].run
	job.dlg = d
	a.transfer = job
	a.openDialog(d)
	client := a.http
	go func() {
		throttle := core.Throttle{Every: 100 * time.Millisecond}
		res, err := share.Upload(ctx, src, o, client, func(sent, total int64) {
			if !throttle.Allow(time.Now(), sent == total) || total <= 0 {
				return
			}
			a.update(func() {
				if a.transfer == job {
					d.progress = float32(sent) / float32(total)
					if sent == total {
						d.paras[0] = "Upload sent · waiting for the server…"
					}
				}
			})
		})
		a.update(func() {
			if a.transfer != job {
				return
			}
			a.stopJob(&a.transfer)
			a.dropPicked()
			if err != nil {
				a.showNotice("Upload failed", err.Error())
				return
			}
			a.uploadResult(res.URL, t)
		})
	}()
}

// uploadResult shows the link of a finished upload or paste. Nothing is posted
// unless the person chooses to.
func (a *App) uploadResult(link string, t shareTarget, deletion ...string) {
	d := &dialogState{title: "Upload complete", width: 700, preview: link,
		paras: []string{"Copy the link, or explicitly send it to " + t.label() + "."}}
	d.actions = []*dlgAction{
		{label: "Close", run: a.closeDialog},
		{label: "Copy link", run: func() { a.copyText(link) }},
		{label: "Insert in draft", run: func() {
			if !a.insertDraft(t, link) {
				d.err = chatChanged
				return
			}
			a.closeDialog()
		}},
	}
	if len(deletion) > 0 && deletion[0] != "" {
		del := deletion[0]
		d.actions = append(d.actions, &dlgAction{label: "Copy deletion link", run: func() { a.copyText(del) }})
	}
	d.actions = append(d.actions, &dlgAction{label: "Send link", primary: true, disabled: !a.canPost(t), run: func() {
		if !a.canPost(t) {
			return
		}
		if t.n.Guest() {
			a.guestSend(t.n, t.name, link, false, t.bound)
		} else {
			a.sendTo(t.n, t.name, link, false)
		}
		a.closeDialog()
	}})
	a.openDialog(d)
}
