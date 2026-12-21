//go:build cgo && !ci

package gioui

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
)

// unsupportedReason says why a profile cannot be used by this first Gio
// client, or "" when it can.
func unsupportedReason(p core.Profile) string {
	switch {
	case p.Backend == "weechat":
		return "WeeChat Relay connections are not yet available in the Gio client"
	case core.IsInjectedBackend(p.Backend):
		return "Injected connections are not yet available in the Gio client"
	case p.Bouncer == "znc":
		return "ZNC connections are not yet available in the Gio client"
	case p.Bouncer == "soju" && p.NetworkID == "":
		return "soju account discovery is not yet available in the Gio client; use a network-scoped profile"
	}
	return ""
}

// networkFor returns the network of a profile, creating it on first use.
func (a *App) networkFor(p core.Profile) *network {
	for _, n := range a.nets {
		if n.profile.ID == p.ID {
			return n
		}
	}
	n := &network{id: p.ID, profile: p}
	n.reset(p)
	a.nets = append(a.nets, n)
	return n
}

// reset gives the network a fresh state for a new session.
func (n *network) reset(p core.Profile) {
	n.profile = p
	n.state = core.NewState(p.Nick)
	n.views = map[string]*bufView{}
	n.lastSpoke = map[string]time.Time{}
	n.closed = core.ClosedBuffers{}
	for k, v := range p.ClosedBuffers {
		if v {
			n.closed[k] = true
		}
	}
	n.status = "Offline"
}

// addSavedProfiles lists configured networks in the sidebar, offline.
func (a *App) addSavedProfiles(profiles []core.Profile) {
	for _, p := range profiles {
		if p.ParentID != "" {
			continue
		}
		n := a.networkFor(p)
		n.notice("Server", "Not connected. Press Ctrl+N to connect.")
	}
}

// connectProfile starts (or restarts) a session for the profile.
func (a *App) connectProfile(p core.Profile, password string) {
	n := a.networkFor(p)
	a.disconnect(n)
	if password == "" {
		password = p.Password
	}
	n.reset(p)
	n.secret = password
	if why := unsupportedReason(p); why != "" {
		n.notice("Server", why)
		n.status = "Unsupported connection type"
		a.selectBuffer(n, "Server")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	n.cancel = cancel
	n.gen++
	gen := n.gen
	n.status = "Connecting · " + n.label()
	n.notice("Server", "Connecting to "+p.Address+"…")
	n.state.HighlightWords = nil
	a.selectBuffer(n, "Server")
	go a.dial(ctx, n, gen, p, password)
}

func (a *App) dial(ctx context.Context, n *network, gen int, p core.Profile, password string) {
	fail := func(err error) {
		a.update(func() {
			if n.gen == gen {
				a.lost(n, gen, err)
			}
		})
	}
	dial, tlsConfig, err := core.Transport(p)
	if err != nil {
		fail(&irc.AuthError{Reason: err.Error()})
		return
	}
	cfg := irc.Config{
		OTRAccount: p.ID, Debugf: core.Debugf, Bouncer: p.Bouncer, BindNetwork: p.NetworkID,
		Address: p.Address, Nick: p.Nick, User: p.Nick, RealName: "Irkki IRC",
		SASLUser: p.SASLUser, SASLPassword: password,
		Plain: p.DisableTLS, TLSConfig: tlsConfig, DialContext: dial,
	}
	client, err := irc.Connect(ctx, cfg)
	if err != nil {
		fail(err)
		return
	}
	stale := false
	a.update(func() {
		if n.gen != gen {
			stale = true
			return
		}
		n.client = client
		n.status = "Registering · " + n.label()
	})
	if stale {
		client.Close()
		return
	}
	events := make(chan irc.Event, 64)
	go client.Run(ctx, events)
	for e := range events {
		e := e
		a.update(func() {
			if n.gen == gen {
				a.handleEvent(n, gen, e)
			}
		})
	}
	a.update(func() {
		if n.gen == gen && ctx.Err() == nil {
			a.lost(n, gen, errors.New("IRC event stream closed"))
		}
	})
}

// handleEvent folds one server event into the network. Caller holds a.mu.
func (a *App) handleEvent(n *network, gen int, e irc.Event) {
	switch {
	case e.Err != nil:
		a.lost(n, gen, e.Err)
		return
	case e.Status != "":
		target := "Server"
		if e.StatusPeer != "" {
			for _, b := range n.state.Buffers {
				if n.state.Roster.Same(b.Name, e.StatusPeer) {
					target = b.Name
				}
			}
		}
		n.state.Buffer(target).Append(e.Status)
	case e.History != nil:
		// IRCv3 history batches are not displayed yet.
	}
	m := e.Message
	if m.Command == "" {
		return
	}
	if m.Command == "TAGMSG" || m.Command == "MARKREAD" || m.Command == "READ" {
		return
	}
	own := n.state.Roster.Same(m.Nick(), n.state.Nick)
	if (m.Command == "PRIVMSG" || m.Command == "NOTICE") && len(m.Params) > 1 {
		n.lastSpoke[n.state.Roster.Fold(m.Nick())] = time.Now()
		if n.state.Roster.Same(m.Params[0], n.state.Nick) {
			n.closed.Reopen(n.state.Roster, m.Nick())
		}
	}
	if n.closed.Swallows(n.state.Roster, n.state.Nick, m) {
		n.state.Roster.Apply(m, n.state.Nick)
		return
	}
	switch m.Command {
	case "353", "366", "332", "331", "333":
		// Membership and topic replies feed the nicklist and the header only.
		n.state.Roster.Apply(m, n.state.Nick)
		if target, topic, ok := core.TopicChange(m); ok {
			n.state.Buffer(target).Topic = topic
		}
		return
	}
	wasServer := a.sel.net == n && a.sel.name == "Server"
	n.state.Apply(m)
	switch m.Command {
	case "001":
		n.ready = true
		n.retry.Reset()
		n.status = "Connected as " + n.state.Nick
		n.notice("Server", "Connected to "+n.label())
		a.autojoin(n, gen)
	case "NICK":
		if own && len(m.Params) > 0 {
			n.status = "Connected as " + n.state.Nick
		}
	case "JOIN":
		if own && len(m.Params) > 0 {
			n.closed.Reopen(n.state.Roster, m.Params[0])
			if (n.joinFocus != "" && n.state.Roster.Same(n.joinFocus, m.Params[0])) || wasServer {
				n.joinFocus = ""
				a.selectBuffer(n, m.Params[0])
			}
		}
	}
	// Anything the user is looking at is read the moment it arrives.
	if a.sel.net == n {
		a.markSelectedRead()
	}
}

// autojoin joins the profile's channels, one every 600ms to stay polite.
func (a *App) autojoin(n *network, gen int) {
	client := n.client
	var channels []string
	for _, ch := range n.profile.Channels {
		if !n.closed.Has(n.state.Roster, ch) {
			channels = append(channels, ch)
		}
	}
	if client == nil || len(channels) == 0 {
		return
	}
	go func() {
		for i, ch := range channels {
			if i > 0 {
				time.Sleep(600 * time.Millisecond)
			}
			stop := false
			a.update(func() { stop = n.gen != gen })
			if stop {
				return
			}
			if err := client.Join(ch); err != nil {
				a.update(func() { n.notice("Server", err.Error()) })
				return
			}
		}
	}()
}

// lost handles a dropped or failed connection and schedules a reconnect when
// the profile asks for one. Caller holds a.mu.
func (a *App) lost(n *network, gen int, err error) {
	if n.cancel != nil {
		n.cancel()
		n.cancel = nil
	}
	if n.client != nil {
		n.client.Close()
		n.client = nil
	}
	n.gen++
	n.ready = false
	n.notice("Server", err.Error())
	decision, delay := n.retry.Next(err, n.profile.Reconnect)
	switch decision {
	case core.ReconnectDenied:
		n.status = "Authentication failed · reconnect stopped"
		return
	case core.ReconnectOff:
		n.status = "Offline · connection lost"
		return
	}
	n.status = fmt.Sprintf("Disconnected · reconnect in %ds", int(delay.Seconds()))
	n.notice("Server", fmt.Sprintf("Reconnecting in %ds…", int(delay.Seconds())))
	next := n.gen
	ctx, cancel := context.WithCancel(context.Background())
	n.cancel = cancel
	go func() {
		t := time.NewTimer(delay)
		defer t.Stop()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		a.update(func() {
			if n.gen != next || ctx.Err() != nil {
				return
			}
			n.gen++
			gen := n.gen
			n.status = "Reconnecting · " + n.label()
			go a.dial(ctx, n, gen, n.profile, n.secret)
		})
	}()
}

// disconnect closes the session but keeps the transcript.
func (a *App) disconnect(n *network) {
	if n.cancel != nil {
		n.cancel()
		n.cancel = nil
	}
	if n.client != nil {
		n.client.Close()
		n.client = nil
	}
	n.gen++
	if n.ready || n.status != "Offline" {
		n.status = "Offline · disconnected"
	}
	n.ready = false
}

// membersOf returns the nicks of a channel, most recent speakers first, for
// tab completion.
func (n *network) membersOf(channel string) []string {
	members := n.state.Roster.Members(channel)
	nicks := make([]string, 0, len(members))
	for _, m := range members {
		if !n.state.Roster.Same(m.Nick, n.state.Nick) {
			nicks = append(nicks, m.Nick)
		}
	}
	sort.SliceStable(nicks, func(i, j int) bool {
		return n.lastSpoke[n.state.Roster.Fold(nicks[i])].After(n.lastSpoke[n.state.Roster.Fold(nicks[j])])
	})
	return nicks
}

func (n *network) knownBuffers() []string {
	var out []string
	for _, b := range n.state.Buffers {
		if b.Name != "Server" {
			out = append(out, b.Name)
		}
	}
	return out
}

// completionCandidates picks what Tab completes at the cursor.
func (a *App) completionCandidates(word string, atStart bool) []string {
	n, _ := a.currentBuffer()
	if n == nil {
		return nil
	}
	switch {
	case strings.HasPrefix(word, "/") && atStart:
		return matchPrefix(word, commandNames())
	case isChannel(word):
		return matchPrefix(word, n.knownBuffers())
	case isChannel(a.sel.name):
		return matchPrefix(word, n.membersOf(a.sel.name))
	}
	return matchPrefix(word, n.knownBuffers())
}
