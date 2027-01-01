package tui

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/rnocx/irkki/internal/certpin"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/remote"
)

var inspectCertificate = core.InspectCertificate

// askState is where the user was when something was asked for. A question
// about it only appears if nothing has been done since.
type askState struct {
	selected selection
	target   *network
	keys     uint
}

func (a *app) askState() askState { return askState{a.selected, a.consoleTarget, a.pressed} }

// certSettle is how long a new question ignores Enter, so one typed as a reply
// just as it appears answers nothing.
var certSettle = 700 * time.Millisecond

var errProfileMoved = errors.New("the server changed meanwhile · nothing was saved")

// certCommand is /server cert and /server unpin for this computer's servers.
func (a *app) certCommand(verb, target string, say func(...string)) {
	var found []core.Profile
	for _, p := range a.profiles {
		if serverType(p) != "" && strings.EqualFold(oneSpaced(p.Name), target) {
			found = append(found, p)
		}
	}
	if len(found) != 1 {
		text := "No server by that name on this computer · /server list"
		if len(found) > 1 {
			text = "Several servers have that name · rename one first"
		}
		say(text)
		a.message(text)
		return
	}
	p := found[0]
	name := clean(p.Name)
	answer := func(text string) {
		say(text)
		a.message(text)
	}
	if verb == "unpin" {
		switch {
		case p.TLSPin == "":
			answer(name + " has no pinned certificate")
		default:
			if err := a.setPin(p, nil); err != nil {
				answer(clean(err.Error()))
				return
			}
			answer("Pin removed · " + name + " is checked as usual from the next connection")
		}
		return
	}
	if !a.persist {
		answer("The demo does not connect to servers.")
		return
	}
	if err := p.CanPin(); err != nil {
		answer(err.Error())
		return
	}
	dialled := p
	if n := a.openNetwork(p.ID); n != nil && dialled.SSHSecret == "" {
		dialled.SSHSecret = n.profile.SSHSecret
	}
	answer("Reading the certificate of " + name + "…")
	asked := a.askState()
	store := a.keychain
	go func() {
		if dialled.SSHSecret == "" && dialled.RememberSSH && store != nil {
			// Without it the tunnel says what is missing.
			dialled.SSHSecret, _ = store.Get(core.CredentialKey(dialled, true))
		}
		report, err := inspectCertificate(a.ctx, dialled)
		a.post(func() {
			if err != nil {
				answer("Cannot read the certificate of " + name + ": " + clean(err.Error()))
				return
			}
			say(remote.CertLines(report, p.PinnedCertificate(), clean)...)
			a.offerLocalPin(p, report, asked, answer)
		})
	}()
}

// promptSafe reports that a question can appear without catching keys meant for
// something else.
func (a *app) promptSafe(asked askState) bool {
	return a.askState() == asked && a.input.GetText() == "" && !a.pages.HasPage("dialog") && a.chrome.panel.kind == panelClosed && a.ui.GetFocus() == a.input
}

// offerLocalPin offers to pin a certificate for one of this computer's servers.
// p is the profile as it was when the certificate was read.
func (a *app) offerLocalPin(p core.Profile, report certpin.Report, asked askState, say func(string)) {
	a.offerPin(p.Name, p.PinnedCertificate(), report, asked, "/server cert "+clean(p.Name), "/server unpin "+clean(p.Name), say, func() {
		fingerprint := report.SHA256
		if err := a.setPin(p, &fingerprint); err != nil {
			say(clean(err.Error()))
			return
		}
		say("Pinned the certificate of " + clean(p.Name) + " · connecting")
		if n := a.openNetwork(p.ID); n == nil {
			if current, ok := a.savedProfile(p.ID); ok {
				a.connectSaved(current)
			}
		} else if n.status != "connected" {
			a.reconnect(n)
		}
	})
}

// offerPin asks whether to trust the certificate in the report, which is the
// one that gets pinned. again and unpin are the commands for where it was asked.
func (a *app) offerPin(server, pinned string, report certpin.Report, asked askState, again, unpin string, say func(string), trust func()) {
	name := clean(server)
	switch {
	case remote.PinMatches(pinned, report):
		say("This is the certificate pinned for " + name)
		return
	case report.Valid() && pinned != "":
		say("It passes the usual checks · " + unpin + " removes the old pin")
		return
	case report.Valid():
		say("It passes the usual checks · no pin is needed")
		return
	case !a.promptSafe(asked):
		say("To trust it, run " + again + " and wait for the question")
		return
	}
	verb := "Trust"
	if pinned != "" {
		verb = "Replace the pinned certificate with"
	}
	answer := ""
	form := tview.NewForm()
	form.AddTextView("", tview.Escape(clean(report.Server+" · "+strings.Join(report.Problems, " · "))), 58, 2, false, false)
	form.AddTextView("", report.SHA256.String(), 48, 2, false, false)
	form.AddTextView("", remote.CertWarning, 58, 3, false, false)
	form.AddInputField("Type y and Enter to trust ", "", 4, nil, func(text string) { answer = text })
	form.AddButton("Cancel", a.dismiss)
	form.SetCancelFunc(a.dismiss)
	field := form.GetFormItem(form.GetFormItemCount() - 1).(*tview.InputField)
	shown := time.Now()
	field.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		// Nothing typed this soon was meant for the question.
		if time.Since(shown) < certSettle {
			return nil
		}
		if event.Key() != tcell.KeyEnter {
			return event
		}
		a.dismiss()
		if answer != "y" {
			say("Nothing was trusted")
			return nil
		}
		trust()
		return nil
	})
	form.SetFocus(form.GetFormItemCount() - 1)
	a.modal(tview.Escape(clean(verb+" this certificate for "+server+"?")), form)
}

// setPin saves or, with a nil fingerprint, removes a server's pin, and brings
// its open networks up to date. Nothing is written if the server was edited
// since p was read.
func (a *app) setPin(p core.Profile, fingerprint *certpin.Fingerprint) error {
	a.saveSettingsNow()
	current, ok := a.savedProfile(p.ID)
	if !ok || !sameConnection(current, p) || !core.SameRoute(current, p) {
		return errProfileMoved
	}
	previous := core.CloneProfiles(a.profiles)
	i := slices.IndexFunc(a.profiles, func(q core.Profile) bool { return q.ID == p.ID })
	if fingerprint == nil {
		a.profiles[i].Unpin()
	} else {
		a.profiles[i].Pin(*fingerprint)
	}
	if err := a.commitProfiles(); err != nil {
		a.profiles = previous
		return err
	}
	saved, _ := a.savedProfile(p.ID)
	for _, n := range a.networks {
		if n.profile.ID == p.ID || n.profile.ParentID == p.ID {
			n.profile.TLSPin, n.profile.TLSPinFor = saved.TLSPin, saved.TLSPinFor
		}
	}
	return nil
}

// certificateFailed follows a connection refused over its certificate. The
// question is only asked for an attempt made from here, and only once.
func (a *app) certificateFailed(n *network, err error, asked bool) {
	report, ok := core.CertificateReport(n.profile, err)
	if !ok {
		return
	}
	id := n.profile.ID
	if n.profile.ParentID != "" {
		id = n.profile.ParentID
	}
	p, ok := a.savedProfile(id)
	if !ok || serverType(p) == "" {
		return
	}
	line := func(text string) {
		n.state.Buffer("Server").Add(core.Entry{Text: text, Unread: true})
		a.render()
	}
	line("Certificate refused: " + clean(strings.Join(report.Problems, " · ")) + " · /server cert " + clean(p.Name) + " shows it")
	if !asked || n.profile.ParentID != "" || !a.persist || !a.promptSafe(n.askedAt) {
		return
	}
	// The server may have been edited while this attempt was under way, and the
	// certificate belongs to the one that was dialled.
	if !core.SameRoute(n.profile, p) {
		return
	}
	for _, text := range remote.CertLines(report, p.PinnedCertificate(), clean) {
		line(text)
	}
	a.offerLocalPin(p, report, n.askedAt, func(text string) {
		line(text)
		a.message(text)
	})
}
