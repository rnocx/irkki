package tui

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
	"github.com/rnocx/irkki/internal/upgrade"
	"github.com/rnocx/irkki/internal/version"
)

// takeOver reads the handoff. One that can't be used leaves a fresh start.
func (a *app) takeOver(data []byte) {
	var h handoff
	if err := json.Unmarshal(data, &h); err != nil || h.Format != upgrade.Format {
		a.consoleWrite(false, []string{"Upgraded, but what the old Irkki handed over can't be read · starting afresh"})
		return
	}
	a.resumption = &h
	// Nothing starts of its own before it has been put back as it was.
	a.remoteStartupDone, a.relayAutoDone = h.RemotesStarted, h.RelayStartedOnce || h.Relay
}

// resume puts the screen back and connects again. It runs once the password
// store has been chosen.
func (a *app) resume() {
	h := a.resumption
	if h == nil {
		return
	}
	a.resumption = nil
	if a.vault != nil && len(h.VaultKey) > 0 {
		if err := a.vault.UnlockKey(h.VaultKey); err != nil {
			a.consoleWrite(false, []string{"Saved passwords stay locked · /vault unlock"})
		}
	}
	byID := map[string]*network{globalConsoleID: a.consoleNet, globalMentionsID: a.mentions,
		globalHelpID: a.help.net, globalScriptsID: a.scriptsNet, globalWindowsID: a.windowsNet}
	for id, buffers := range h.Windows {
		if n := byID[id]; n != nil {
			for _, saved := range buffers {
				n.state.Load(saved)
			}
		}
	}
	for _, id := range h.Dismissed {
		a.dismissed[id] = true
	}
	var connect []func()
	online, dropped := map[string]bool{}, map[string]bool{}
	for _, s := range h.Networks {
		if parent := s.Profile.ParentID; parent != "" {
			// A login that now points elsewhere has other networks.
			if dropped[parent] {
				continue
			}
			s.Online = s.Online && online[parent]
		}
		n, p := a.seed(s)
		byID[p.ID] = n
		// A bouncer's networks are connected again by their parent.
		if p.ParentID != "" {
			continue
		}
		online[p.ID] = s.Online
		was := s.Profile
		dropped[p.ID] = was.Bouncer != p.Bouncer || p.Bouncer != "" && (was.Address != p.Address || was.SASLUser != p.SASLUser)
		if s.Online {
			connect = append(connect, func() { a.reattach(n, p, s) })
		}
	}
	restore := func(at place) (selection, bool) {
		n := byID[at.ID]
		return selection{n, at.Name}, n != nil && at.Name != ""
	}
	a.carried = map[string]carried{}
	a.splitHorizontal = h.SplitHorizontal
	for _, remote := range h.Remotes {
		a.carried[remote.Name] = remote.carried
		// A remote's buffers arrive later, and the panes follow them there.
		if remote.ID == h.Selected.ID {
			a.selectBuffer(a.consoleSelection())
		}
	}
	if s, ok := restore(h.Selected); ok {
		if h.Input != "" {
			a.view(s).Draft = h.Input
		}
		a.selectBuffer(s)
		if a.selected == s {
			a.input.SetText(h.Input)
		}
	}
	if s, ok := restore(h.Split); ok && h.SplitActive {
		a.splitSelection, a.splitActive, a.splitHorizontal = s, true, h.SplitHorizontal
		a.relayout()
	}
	for _, start := range connect {
		start()
	}
	for _, remote := range h.Remotes {
		a.openRemote(remote.Name, false)
	}
	a.resumeHosting(h.Relay, h.Web)
	to := version.Get().Release
	note := "Upgraded from " + clean(h.From) + " to " + to
	switch {
	case upgrade.FellBack:
		note = "The new Irkki would not start · still running " + to
	case h.From == to:
		note = "Restarted · " + to
	}
	a.consoleWrite(false, []string{note})
	a.message(note)
	a.render()
}

// seed rebuilds a network as it was, not yet connected.
func (a *app) seed(s netHandoff) (*network, core.Profile) {
	// The saved profile may have been edited since, and it wins.
	p, ok := a.savedProfile(s.Profile.ID)
	if !ok {
		p = s.Profile
	}
	n := &network{profile: p, state: core.NewState(p.Nick), views: map[string]*bufferView{}, status: "disconnected",
		unattended: s.Unattended, pendingSeq: s.Sent, closed: core.ClosedBuffers{}}
	// What was typed for one server is only ever used there again.
	if core.CredentialKey(p, false) == s.PasswordKey {
		n.secret, n.joinKeys = s.Password, s.JoinKeys
	}
	if core.CredentialKey(p, true) == s.SSHKey {
		n.profile.SSHSecret = s.SSHSecret
	}
	for key, closed := range p.ClosedBuffers {
		if closed {
			n.closed[key] = true
		}
	}
	n.profile.ClosedBuffers = n.closed
	n.state.HighlightWords = append([]string(nil), a.visual.HighlightKeywords...)
	for _, saved := range s.Buffers {
		n.state.Load(saved)
	}
	n.state.Buffer("Server")
	// Set only now, so that nothing carried over raises an alert or is logged.
	n.state.OnAlert = func(buffer string, e core.Entry) { a.alert(n, buffer, e) }
	n.attachHistory()
	for name, draft := range s.Drafts {
		a.view(selection{n, name}).Draft = draft
	}
	// Connecting treats it as a connection that dropped, which keeps what is on
	// it and rejoins the channels.
	if s.Online {
		n.status = "connected"
	}
	a.networks = append(a.networks, n)
	// One you had disconnected keeps its buffers tucked away.
	if !s.Online {
		a.suspendConnectionBuffers(n)
	}
	return n, p
}

// shelve leaves a network that was connected before disconnected.
func (a *app) shelve(n *network, why string) {
	n.status = "disconnected"
	// As after a lost connection, what is cached stays in view.
	if a.classic() {
		n.recovery.Begin(time.Now())
	}
	n.state.Buffer("Server").Add(core.Entry{Text: why, Unread: true})
	a.suspendConnectionBuffers(n)
}

// reattach connects a network that was connected before.
func (a *app) reattach(n *network, p core.Profile, s netHandoff) {
	password := p.Password
	// A password is only ever sent where it was being sent.
	if core.CredentialKey(p, false) == s.PasswordKey && s.Password != "" {
		password = s.Password
	}
	if core.CredentialKey(p, true) == s.SSHKey {
		p.SSHSecret = s.SSHSecret
	}
	stop := func(why string) {
		a.shelve(n, why)
		// Nothing will bring a bouncer's networks up without it.
		for _, child := range a.networks {
			if child.profile.ParentID == p.ID && child.status == "connected" {
				a.shelve(child, "Not reconnected, as the bouncer login wasn't")
			}
		}
		a.render()
	}
	needs := p.SASLUser != "" || p.Backend == "weechat" || core.IsInjectedBackend(p.Backend)
	switch {
	case s.Code:
		stop("Not reconnected, as it needs a fresh one-time code · /reconnect")
		return
	case password != "" || !needs && !(p.RememberSSH && p.SSHSecret == ""):
		a.connectNetwork(p, password, "", false)
		n.unattended = s.Unattended
		return
	}
	store := a.keychain
	if store == nil || needs && !p.RememberPassword {
		stop("Not reconnected, as its password isn't saved · /reconnect")
		return
	}
	generation := n.generation
	go func() {
		var secret, ssh string
		var err error
		if p.RememberPassword {
			secret, err = store.Get(core.CredentialKey(p, false))
		}
		if p.RememberSSH && p.SSHSecret == "" {
			ssh, _ = store.Get(core.CredentialKey(p, true))
		}
		a.post(func() {
			if generation != n.generation {
				return
			}
			if err != nil && (needs || !errors.Is(err, credentials.ErrNotFound)) {
				stop("Not reconnected, its password can't be read · /reconnect")
				return
			}
			if ssh != "" {
				p.SSHSecret = ssh
			}
			a.connectNetwork(p, secret, "", false)
			n.unattended = s.Unattended
		})
	}()
}
