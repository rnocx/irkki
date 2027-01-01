//go:build cgo && !ci

package gioui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"

	"github.com/rnocx/irkki/internal/certpin"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relayapi"
	"github.com/rnocx/irkki/internal/remote"
	"github.com/rnocx/irkki/internal/scripthost"
	"github.com/rnocx/irkki/internal/session"
)

var inspectCertificate = core.InspectCertificate

// certSettle is how long a new certificate dialog ignores the button that
// trusts, so a click already on its way does nothing.
var certSettle = 700 * time.Millisecond

var errPinMoved = errors.New("the server changed meanwhile · nothing was saved")

// serverByName is the saved server /server cert and unpin name.
func (a *App) serverByName(target string) (core.Profile, string) {
	var found []core.Profile
	for _, n := range a.savedServers() {
		if p := n.edited(); strings.EqualFold(remote.OneSpaced(p.Name), target) {
			found = append(found, p)
		}
	}
	switch len(found) {
	case 0:
		return core.Profile{}, "No server by that name on " + here + " · /server list"
	case 1:
		return found[0], ""
	}
	return core.Profile{}, "Several servers on " + here + " have that name · rename one first"
}

// inTheWay reports something a certificate dialog must not appear over. The
// Connections window doesn't count, as connecting often starts there.
func (a *App) inTheWay() bool {
	return a.switcher.open || a.notice != nil || a.prompt != nil || a.dlg != nil || a.menu != nil || a.browser.open || a.settings.open || a.search.open || a.netstat.open || a.scripts.ui.open
}

// showCertificate reads the certificate of a saved server and offers to pin it.
func (a *App) showCertificate(p core.Profile, say func(...string)) {
	name := scripthost.Clean(p.Name)
	if a.demo || !a.mgr.Persist {
		say("The demo does not connect to servers.")
		return
	}
	if err := p.CanPin(); err != nil {
		say(err.Error())
		return
	}
	say("Reading the certificate of " + name + "…")
	dialled := p
	if n := a.netOf(a.mgr.Network(p.ID)); n != nil && dialled.SSHSecret == "" {
		dialled.SSHSecret = n.Profile.SSHSecret
	}
	at, window := a.clickState(), a.connect.open
	go func() {
		if dialled.SSHSecret == "" && dialled.RememberSSH {
			// Without it the tunnel says what is missing.
			if store, _, err := a.resolveStore(); err == nil {
				dialled.SSHSecret, _ = store.Get(core.CredentialKey(dialled, true))
			}
		}
		report, err := inspectCertificate(context.Background(), dialled)
		a.update(func() {
			if err != nil {
				say("Cannot read the certificate of " + name + ": " + scripthost.Clean(err.Error()))
				return
			}
			lines := remote.CertLines(report, p.PinnedCertificate(), scripthost.Clean)
			say(lines...)
			switch {
			// The Connections window covers the buffer the lines went to.
			case window && !a.inTheWay() && (report.Valid() || remote.PinMatches(p.PinnedCertificate(), report)):
				d := &dialogState{title: "Certificate of " + name, width: 620, paras: []string{strings.Join(lines, "\n")}}
				d.actions = []*dlgAction{{label: "Close", primary: true, run: a.closeDialog}}
				a.openDialog(d)
			case remote.PinMatches(p.PinnedCertificate(), report):
				say("This is the certificate pinned for " + name)
			case report.Valid() && p.PinnedCertificate() != "":
				say("It passes the usual checks · /server unpin " + name + " removes the old pin")
			case report.Valid():
				say("It passes the usual checks · no pin is needed")
			// Asked from the Connections window, which is still open.
			case a.clickState() != at || a.inTheWay():
				say("To trust it, run /server cert " + name + " again and stay in this buffer")
			default:
				a.localCertificateDialog(p, report)
			}
		})
	}()
}

// localCertificateDialog offers to pin a certificate for one of this computer's
// servers. p is the profile as it was when the certificate was read.
func (a *App) localCertificateDialog(p core.Profile, report certpin.Report) {
	a.certificateDialog(p.Name, p.PinnedCertificate(), report, func() {
		fingerprint := report.SHA256
		a.setPin(p, &fingerprint)
	})
}

// certificateDialog asks whether to trust the certificate in the report, which
// is the one that gets pinned. Cancel is the default, and no key alone trusts
// anything.
func (a *App) certificateDialog(server, pinned string, report certpin.Report, pin func()) {
	name := scripthost.Clean(server)
	lines := remote.CertLines(report, pinned, scripthost.Clean)
	d := &dialogState{title: "Can't verify " + name, width: 620, paras: []string{strings.Join(lines, "\n"), remote.CertWarning}}
	trust := "Trust this certificate"
	if pinned != "" {
		d.title, trust = "The certificate of "+name+" changed", "Replace pin"
		d.paras = append(d.paras, "It isn't the one you pinned. The operator may have renewed it, or someone may be intercepting the connection.")
	}
	shown := time.Now()
	d.actions = []*dlgAction{
		{label: trust, run: func() {
			if time.Since(shown) < certSettle {
				return
			}
			a.closeDialog()
			pin()
		}},
		{label: "Cancel", primary: true, run: a.closeDialog},
	}
	a.openDialog(d)
}

// removePinDialog is offered when the server's new certificate needs no pin.
func (a *App) removePinDialog(p core.Profile, report certpin.Report) {
	name := scripthost.Clean(p.Name)
	d := &dialogState{title: "The certificate of " + name + " changed", width: 620, paras: []string{
		strings.Join(remote.CertLines(report, p.PinnedCertificate(), scripthost.Clean), "\n"),
		"It isn't the one you pinned, so Irkki didn't connect. This one passes the usual checks, so removing the pin is enough."}}
	d.actions = []*dlgAction{
		{label: "Remove pin", run: func() { a.closeDialog(); a.setPin(p, nil) }},
		{label: "Cancel", primary: true, run: a.closeDialog},
	}
	a.openDialog(d)
}

// setPin saves or, with a nil fingerprint, removes a server's pin, and brings
// its networks up to date. Nothing is written if the server was edited since p
// was read. A server that was pinned is connected.
func (a *App) setPin(p core.Profile, fingerprint *certpin.Fingerprint) {
	name, asked := scripthost.Clean(p.Name), a.sel
	// What the Connections form still holds goes first, or it would be lost or
	// overwrite this.
	if a.connect.loaded != "" && a.connect.dirty {
		a.flushForm(false, nil)
	}
	next := p
	if fingerprint == nil {
		next.Unpin()
	} else {
		next.Pin(*fingerprint)
	}
	a.saves.add(func() {
		err := core.UpdateConfig(func(cfg *core.Config) error {
			i := slices.IndexFunc(cfg.Profiles, func(q core.Profile) bool { return q.ID == p.ID })
			if i < 0 || !remote.SameConnection(cfg.Profiles[i], p) || !core.SameRoute(cfg.Profiles[i], p) {
				return errPinMoved
			}
			cfg.Profiles[i].TLSPin, cfg.Profiles[i].TLSPinFor = next.TLSPin, next.TLSPinFor
			return nil
		})
		a.update(func() {
			if err != nil {
				a.answerAt(asked, []string{scripthost.Clean(err.Error())})
				return
			}
			n := a.netOf(a.mgr.Network(p.ID))
			if n != nil {
				for _, m := range append([]*session.Network{n.Network}, a.mgr.Children(n.Network)...) {
					m.Profile.TLSPin, m.Profile.TLSPinFor = next.TLSPin, next.TLSPinFor
				}
				if n.saved != nil {
					n.saved.TLSPin, n.saved.TLSPinFor = next.TLSPin, next.TLSPinFor
				}
			}
			// Or the next edit there would look like it clashed with this.
			if a.connect.loaded == p.ID {
				a.connect.base.TLSPin, a.connect.base.TLSPinFor = next.TLSPin, next.TLSPinFor
			}
			if fingerprint == nil {
				a.answerAt(asked, []string{"Pin removed · " + name + " is checked as usual from the next connection"})
				return
			}
			a.answerAt(asked, []string{"Pinned the certificate of " + name})
			if n != nil && !n.Ready {
				a.connectSaved(n)
			}
		})
	})
}

// askForCertificate notes that someone here started this attempt.
func (a *App) askForCertificate(sn *session.Network) {
	if a.starting[sn.ID] {
		delete(a.starting, sn.ID)
		return
	}
	if a.certAsked == nil {
		a.certAsked = map[string]int{}
	}
	a.certAsked[sn.ID] = a.visits
	sn.AskCertificate()
}

// certificateFailed follows a connection refused over its certificate. The
// dialog only opens for an attempt made from here, and only where it can't
// catch a click or a key meant for something else.
func (a *App) certificateFailed(sn *session.Network, report certpin.Report, asked bool) {
	n := a.netOf(sn)
	at, ok := a.certAsked[n.ID]
	delete(a.certAsked, n.ID)
	if !asked || !ok || at != a.visits || a.demo || !a.mgr.Persist || n.Parent != nil || a.input.Text() != "" {
		return
	}
	if a.inTheWay() {
		return
	}
	p := n.edited()
	// The server may have been edited while this attempt was under way, and the
	// certificate belongs to the one that was dialled.
	if remote.ServerType(p) == "" || !core.SameRoute(n.Profile, p) {
		return
	}
	if report.Valid() {
		if p.PinnedCertificate() != "" {
			a.removePinDialog(p, report)
		}
		return
	}
	a.localCertificateDialog(p, report)
}

// hostCert shows, pins or unpins the certificate of one of a host's servers.
// The host reads it, and this computer only sees what it reports.
func (a *App) hostCert(p hostPlace, verb, id, server string) {
	n, say := p.n, p.say
	host, name := n.Label(), scripthost.Clean(server)
	// send makes one change on the host and answers with done.
	send := func(request func(*relayapi.Client) (string, error), done string) {
		client, current, ok := a.hostBegin(p)
		if !ok {
			return
		}
		go func() {
			code, err := request(client)
			a.update(func() {
				delete(a.hostBusy, n.Network)
				switch {
				case errors.Is(err, relayapi.ErrUncertain) || !current():
					say("The change may have happened · check " + p.cmd + "server cert " + name)
				case err != nil:
					say(scripthost.Clean(err.Error()))
				case code != "":
					say(p.hint(remote.ServerRefusal(code, host)))
				default:
					say(done)
				}
			})
		}()
	}
	if verb == "unpin" {
		send(func(c *relayapi.Client) (string, error) { return c.HostUnpin(id) },
			"Pin removed on "+host+" · "+name+" is checked as usual from its next connection")
		return
	}
	client, current, ok := a.hostBegin(p)
	if !ok {
		return
	}
	at := a.clickState()
	say("Asking " + host + " for the certificate of " + name + "…")
	go func() {
		reply, err := client.HostCertificate(id)
		a.update(func() {
			delete(a.hostBusy, n.Network)
			switch {
			case !current():
				say(host + " reconnected before it answered · ask again")
				return
			case err != nil:
				say(scripthost.Clean(err.Error()))
				return
			case reply.Code != "":
				say(p.hint(remote.ServerRefusal(reply.Code, host)))
				return
			}
			report, err := remote.HostReport(reply)
			if err != nil {
				say(host + " sent a certificate this app can't read")
				return
			}
			say(remote.CertLines(report, reply.Pinned, scripthost.Clean)...)
			switch {
			case remote.PinMatches(reply.Pinned, report):
				say("This is the certificate pinned for " + name)
			case report.Valid() && reply.Pinned != "":
				say("It passes the usual checks · " + p.cmd + "server unpin " + name + " removes the old pin")
			case report.Valid():
				say("It passes the usual checks · no pin is needed")
			case reply.Offer == "":
				say("There is nothing to pin")
			case !p.here() || a.clickState() != at:
				say("To trust it, run " + p.cmd + "server cert " + name + " again and stay here")
			default:
				a.certificateDialog(server, reply.Pinned, report, func() {
					send(func(c *relayapi.Client) (string, error) { return c.HostPin(id, reply.Offer, reply.SHA256) },
						"Pinned on "+host+" · connect "+name+" there to use it")
				})
			}
		})
	}()
}

// pinItems is the pinned certificate of the profile in the Connections window.
func (a *App) pinItems(p core.Profile) []layout.Widget {
	c := &a.connect
	pin := p.PinnedCertificate()
	if pin == "" {
		return nil
	}
	return []layout.Widget{
		a.lf("Pinned certificate", "", a.sans(12, a.col.Fg, pin).Layout),
		a.note("This certificate is accepted in place of the usual checks. Changing the server address, TLS name or SSH server stops that."),
		func(gtx layout.Context) layout.Dimensions {
			if c.showCert.Clicked(gtx) {
				a.showCertificate(p, func(lines ...string) { a.answerAt(selection{name: consoleView}, lines) })
			}
			if c.unpin.Clicked(gtx) {
				a.setPin(p, nil)
			}
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(a.button(&c.showCert, "Show certificate", false)),
				layout.Rigid(spacer(8, 0)),
				layout.Rigid(a.button(&c.unpin, "Remove", false)),
			)
		},
	}
}
