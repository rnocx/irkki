package tui

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/upgrade"
	"github.com/rnocx/irkki/internal/version"
)

// Resume is what the program before this one handed over. Set it before Run.
var Resume []byte

var (
	checkUpgrade = upgrade.Check
	stillThere   = upgrade.Candidate.Unchanged
)

// handoff is what crosses to the next program. It is only ever held in memory.
type handoff struct {
	Format   int
	From     string // the release that wrote this
	Networks []netHandoff
	// Windows are the buffers that belong to no server, by their network's ID.
	Windows          map[string][]core.SavedBuffer
	Selected, Split  place
	SplitActive      bool
	SplitHorizontal  bool
	Input            string
	Dismissed        []string
	Remotes          []remoteHandoff // saved Irkki relays that were connected
	VaultKey         []byte
	Relay, Web       bool // hosting that was running
	RelayStartedOnce bool
	RemotesStarted   bool
}

type remoteHandoff struct {
	ID, Name string
	carried
}

// carried is what waits for a remote to connect again. A draft may be a
// password, so it only goes back to the address it was typed for.
type carried struct {
	Address string
	Drafts  []carriedDraft
}

// carriedDraft is what a guest had in one of a remote's buffers. The host names
// its buffers afresh on each run, so the chat is noted too.
type carriedDraft struct {
	Name, Server, Kind, Channel, Text string
	Held, Selected, Split             bool
}

type place struct{ ID, Name string }

type netHandoff struct {
	Profile core.Profile
	// Password and SSHSecret are used only if the saved profile still has the
	// same credential keys.
	Password, PasswordKey    string
	SSHSecret, SSHKey        string
	Online, Code, Unattended bool
	// Sent numbers the lines of our own that the server doesn't echo. Starting
	// over would give new lines the names of old ones.
	Sent             uint64
	Buffers          []core.SavedBuffer
	Drafts, JoinKeys map[string]string
}

// wanted reports that a network is connected or on its way there.
func wanted(n *network) bool {
	switch n.status {
	case "connected", "connecting", "waiting for bouncer":
		return true
	}
	return strings.HasPrefix(n.status, "retry in ")
}

// sendsItsHistory reports a backend whose host sends the lines again on every
// connection, so carrying them over would only repeat them.
func sendsItsHistory(p core.Profile) bool { return p.Backend != "" && p.Backend != "irc" }

func (a *app) handoff(transcripts bool) handoff {
	h := handoff{Format: upgrade.Format, From: version.Get().Release, Windows: map[string][]core.SavedBuffer{},
		SplitActive: a.splitActive, SplitHorizontal: a.splitHorizontal, RelayStartedOnce: a.relayAutoDone, RemotesStarted: a.remoteStartupDone,
		Input: a.input.GetText()}
	h.Relay, h.Web = a.hosting()
	at := func(s selection) place {
		if s.n == nil {
			return place{}
		}
		return place{s.n.profile.ID, s.name}
	}
	h.Selected, h.Split = at(a.selected), at(a.splitSelection)
	for id := range a.dismissed {
		h.Dismissed = append(h.Dismissed, id)
	}
	if a.vault != nil {
		h.VaultKey, _ = a.vault.Key()
	}
	save := func(buffers []*core.Buffer) []core.SavedBuffer {
		var out []core.SavedBuffer
		for _, b := range buffers {
			saved := b.Save()
			if !transcripts {
				saved.Entries, saved.Unread, saved.Highlights = protectedMark(saved.Entries), 0, 0
			}
			out = append(out, saved)
		}
		return out
	}
	for _, n := range []*network{a.consoleNet, a.mentions} {
		h.Windows[n.profile.ID] = save(n.state.Buffers)
	}
	for _, n := range a.networks {
		if n.profile.Backend == "irkki" {
			if wanted(n) {
				h.Remotes = append(h.Remotes, remoteHandoff{n.profile.ID, n.profile.Name, carried{n.profile.Address, a.remoteDrafts(n)}})
			}
			continue
		}
		s := netHandoff{Profile: n.profile, Password: n.secret, SSHSecret: n.profile.SSHSecret,
			PasswordKey: core.CredentialKey(n.profile, false), SSHKey: core.CredentialKey(n.profile, true),
			Online: wanted(n), Code: n.usedCode, Unattended: n.unattended, Sent: n.pendingSeq, Drafts: map[string]string{}, JoinKeys: n.joinKeys}
		var buffers []*core.Buffer
		if n.state != nil {
			buffers = append(buffers, n.state.Buffers...)
			// The ones set aside while a connection is down.
			for _, b := range n.offlineBuffers {
				if !slices.ContainsFunc(buffers, func(c *core.Buffer) bool { return n.state.Roster.Same(b.Name, c.Name) }) {
					buffers = append(buffers, b)
				}
			}
		}
		s.Buffers = save(buffers)
		if sendsItsHistory(n.profile) {
			for i := range s.Buffers {
				s.Buffers[i].Entries, s.Buffers[i].Unread, s.Buffers[i].Highlights = protectedMark(s.Buffers[i].Entries), 0, 0
			}
		}
		for key, v := range n.views {
			if v.Draft != "" {
				s.Drafts[key] = v.Draft
			}
		}
		h.Networks = append(h.Networks, s)
	}
	return h
}

// protectedMark stands in for lines left behind where one of them was
// encrypted, as that is what keeps a chat from relay and web guests.
func protectedMark(entries []core.Entry) []core.Entry {
	for _, e := range entries {
		if e.Lock != otr.LockNone || strings.HasPrefix(e.Text, "[OTR]") || strings.Contains(e.Text, "=otr=") {
			return []core.Entry{{Text: "[OTR] Earlier encrypted lines were not carried over", At: e.At, Lock: e.Lock, Personal: true}}
		}
	}
	return nil
}

// remoteDrafts is what is half typed in a remote's buffers, and where the panes
// are.
func (a *app) remoteDrafts(n *network) []carriedDraft {
	var out []carriedDraft
	for name, b := range n.shown {
		s := selection{n, name}
		v := a.view(s)
		d := carriedDraft{Name: name, Text: v.Draft, Held: v.heldDraft, Selected: a.selected == s, Split: a.splitActive && a.splitSelection == s}
		if d.Selected {
			d.Text = a.input.GetText()
		}
		if d.Text == "" && !d.Selected && !d.Split {
			continue
		}
		key := n.chatKey(b)
		d.Server, d.Kind, d.Channel = key.server, key.kind, key.channel
		out = append(out, d)
	}
	// Ones still waiting for their buffer to come back.
	for name, k := range n.kept {
		out = append(out, carriedDraft{name, k.key.server, k.key.kind, k.key.channel, k.text, k.held, k.selected, k.split})
	}
	return out
}

// takeCarried gives a remote that is connecting what was half typed before the
// upgrade, to be put back when its buffers arrive.
func (a *app) takeCarried(n *network, p core.Profile) {
	was, ok := a.carried[p.Name]
	if !ok || p.Backend != "irkki" {
		return
	}
	delete(a.carried, p.Name)
	if was.Address != p.Address {
		return
	}
	drafts, home := was.Drafts, a.remoteHome(n)
	// The panes wait in the remote's home for its buffers, unless they are
	// already in use.
	for _, d := range drafts {
		if d.Selected && (a.selected.n == nil || isConsole(a.selected)) && a.input.GetText() == "" {
			a.selectBuffer(home)
		}
		if d.Split && !a.splitActive {
			a.splitSelection, a.splitActive = home, true
			a.relayout()
		}
	}
	n.kept = map[string]keptDraft{}
	for _, d := range drafts {
		n.kept[d.Name] = keptDraft{key: chatKey{d.Server, d.Kind, d.Channel}, text: d.Text, held: d.Held, selected: d.Selected, split: d.Split,
			settled: true, visited: a.chrome.visited, home: a.input.GetText(), uses: a.homeUses, at: time.Now()}
	}
}

// upgradeCommand is /upgrade, which only someone at this terminal can run.
func (a *app) upgradeCommand(args []string) {
	answer := func(text string) {
		// The paths of this computer aren't for its guests.
		a.consoleWrite(false, []string{text})
		a.message(text)
		a.render()
	}
	check, force := false, false
	switch {
	case len(args) == 0:
	case len(args) == 1 && args[0] == "check":
		check = true
	case len(args) == 1 && args[0] == "-force":
		force = true
	default:
		answer("Usage: /upgrade [check|-force]")
		return
	}
	if !a.persist {
		answer("The demo can't be upgraded.")
		return
	}
	if a.upgrading {
		answer("Already looking at the installed Irkki")
		return
	}
	a.upgrading = true
	from := version.Get().Release
	go func() {
		c, err := checkUpgrade(context.Background())
		a.post(func() {
			a.upgrading = false
			if err != nil {
				answer("Can't upgrade · " + clean(err.Error()))
				return
			}
			builds := from + " (" + c.Current + ") → " + clean(c.Release) + " (" + c.Sum + ")"
			for _, lacks := range c.Lacks {
				answer("The installed build has no " + lacks)
			}
			switch {
			case c.Same() && !force:
				answer("Already running the installed build, " + from + " · /upgrade -force restarts anyway")
				return
			case check:
				answer("/upgrade would restart into " + clean(c.Path) + " · " + builds)
				return
			case c.NewFormat && !force:
				answer("The installed Irkki can't read what this one hands over · /upgrade -force restarts it empty")
				return
			}
			if busy := a.saving(); busy != "" {
				answer("Not yet · " + busy)
				return
			}
			if lost := a.wouldLose(); len(lost) > 0 && !force {
				answer("Not upgrading, as it would end " + strings.Join(lost, " and ") + " · /upgrade -force goes ahead")
				return
			}
			answer("Restarting · " + builds)
			a.restartInto(c, answer)
		})
	}()
}

// saving names a change that must finish before the program can go.
func (a *app) saving() string {
	switch {
	case a.serverSaving || len(a.hostChanging) > 0:
		return "a server is being saved"
	case a.credentialStorePending || a.hostReading || len(a.remoteSaving) > 0:
		return "saved passwords are in use"
	case a.hostingBusy():
		return "the web or relay settings are being saved"
	}
	return ""
}

// wouldLose names what a restart ends for good.
func (a *app) wouldLose() []string {
	var out []string
	if a.job != nil {
		out = append(out, "an upload")
	}
	otr, unsent := false, false
	for _, n := range a.networks {
		for _, queue := range n.pending {
			unsent = unsent || len(queue) > 0
		}
		if n.irc == nil || n.state == nil {
			continue
		}
		for _, b := range n.state.Buffers {
			if _, ok := n.irc.OTRSession(b.Name); ok {
				otr = true
			}
		}
	}
	if otr {
		out = append(out, "an OTR conversation")
	}
	if unsent {
		out = append(out, "a message still on its way")
	}
	return out
}

// restartInto hands everything over and closes down. Nothing is torn down until
// the handoff is safely stored.
func (a *app) restartInto(c upgrade.Candidate, answer func(string)) {
	a.saveSettingsNow()
	if err := a.commitProfiles(); err != nil {
		answer("Not upgrading, the settings can't be saved · " + clean(err.Error()))
		return
	}
	if !stillThere(c) {
		answer("The installed file changed · run /upgrade again")
		return
	}
	first := a.handoff(true)
	// prepare stores a handoff, leaving the lines behind where little fits.
	prepare := func(h handoff) (*upgrade.Request, bool, error) {
		request, err := upgrade.Prepare(c.Path, h)
		if err == nil {
			return request, false, nil
		}
		stripped := a.handoff(false)
		stripped.Relay, stripped.Web, stripped.RelayStartedOnce = h.Relay, h.Web, h.RelayStartedOnce
		request, err = upgrade.Prepare(c.Path, stripped)
		return request, true, err
	}
	request, stripped, err := prepare(first)
	if err != nil {
		answer("Not upgrading · " + clean(err.Error()))
		return
	}
	if stripped {
		answer("The scrollback is too large to carry over on this system")
	}
	// Guests must not send down connections that are about to close. The
	// handoff already notes that these were running.
	a.stopRelay()
	a.stopWeb()
	a.upgrading, a.quitting = true, true
	var goodbyes []<-chan struct{}
	var quitting []func() <-chan struct{}
	for _, n := range a.networks {
		// Nothing that happens from here on is this program's to act on.
		n.generation++
		if client := n.irc; client != nil {
			quitting = append(quitting, func() <-chan struct{} { return client.Quit("Upgrading") })
		}
	}
	go func() {
		// A server holds the nickname until it has seen the connection end.
		sent := make(chan struct{})
		go func() {
			for _, quit := range quitting {
				goodbyes = append(goodbyes, quit())
			}
			close(sent)
		}()
		limit := time.After(3 * time.Second)
		select {
		case <-sent:
		wait:
			for _, gone := range goodbyes {
				select {
				case <-gone:
				case <-limit:
					// The limit is for all of them together.
					break wait
				}
			}
		case <-limit:
		}
		a.post(func() {
			// Taken again, so that what was typed or read meanwhile goes too.
			again := a.handoff(true)
			again.Relay, again.Web, again.RelayStartedOnce = first.Relay, first.Web, first.RelayStartedOnce
			if latest, _, err := prepare(again); err == nil {
				request.Discard()
				request = latest
			}
			a.restart = request
			a.shutdown()
		})
	}()
}
