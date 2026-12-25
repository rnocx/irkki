//go:build cgo && !ci

package gioui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/history"
	"github.com/rnocx/irkki/internal/injected"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/preview"
	"github.com/rnocx/irkki/internal/session"
	"github.com/rnocx/irkki/internal/showcase"
)

// demoNow is the demo's clock. The screenshot test pins it, so that the
// pictures carry the same times on every run.
var demoNow = time.Now

// loadDemo fills the window with two fake networks, for screenshots and for
// trying the interface without an IRC server. It never opens a connection.
func (a *App) loadDemo() {
	y, mo, day := demoNow().Date()
	now := time.Date(y, mo, day, 11, 0, 0, 0, time.Local)
	libera := a.netOf(a.mgr.Add(core.Profile{ID: "demo-libera", Name: showcase.Libera, Address: showcase.LiberaAddr, Nick: showcase.Nick, Reconnect: true}))
	oftc := a.netOf(a.mgr.Add(core.Profile{ID: "demo-oftc", Name: showcase.OFTC, Address: showcase.OFTCAddr, Nick: showcase.Nick, Reconnect: true}))
	// Saved but offline: these stay out of the sidebar and show up in the
	// Connections window only.
	a.mgr.Add(core.Profile{ID: "demo-snoonet", Name: "Snoonet", Address: "irc.snoonet.org:6697", Nick: showcase.Nick, Reconnect: true})
	a.mgr.Add(core.Profile{ID: "demo-efnet", Name: "EFnet", Address: "irc.efnet.org:6667", Nick: showcase.Nick})
	for _, n := range []*network{libera, oftc} {
		n.Ready = true
		n.Status = showcase.Nick + " · connected"
		n.State.Nick = showcase.Nick
		n.State.Roster.Apply(irc.Message{Command: "005", Params: []string{showcase.Nick, "PREFIX=(qaohv)~&@%+", "supported"}}, showcase.Nick)
	}
	at := func(min int, sec int) time.Time {
		return now.Add(-time.Hour).Add(time.Duration(min)*time.Minute + time.Duration(sec)*time.Second)
	}
	// Keepalive samples for /netstatus: a slow start, a missed reply, a spike.
	for i, rtt := range []int{48, 52, 47, 61, 55, 310, 0, 58, 49, 46, 51, 87, 54, 50} {
		libera.demoPing = append(libera.demoPing, irc.PingSample{At: now.Add(time.Duration(i-14) * 30 * time.Second), RTT: time.Duration(rtt) * time.Millisecond, Missed: rtt == 0})
		oftc.demoPing = append(oftc.demoPing, irc.PingSample{At: now.Add(time.Duration(i-14) * 30 * time.Second), RTT: time.Duration(rtt+90) * time.Millisecond, Missed: false})
	}
	feed := func(n *network, buffer string, lines []showcase.Line) {
		b := n.State.Buffer(buffer)
		for _, m := range lines {
			b.Add(core.Entry{Text: "<" + m.Nick + "> " + m.Text, At: at(m.Min, m.Sec), Unread: m.Unread, Highlight: m.Highlight})
		}
	}
	feed(libera, "#irkki", showcase.Irkki)
	b := libera.State.Buffer("#irkki")
	b.Topic = showcase.IrkkiTopic
	b.Add(core.Entry{Text: "* Theo joined #irkki", At: at(41, 50), Kind: core.EventJoin})
	b.Add(core.Entry{Text: "* Sam sets mode +v Theo", At: at(41, 55), Kind: core.EventMode})
	b.Add(core.Entry{Text: "* Robin waves hello", At: at(47, 40), Unread: true})
	b.Entries[len(b.Entries)-1].Unread = true

	// IRC colour and style codes, for the formatting screenshot.
	sty := libera.State.Buffer("#styles")
	sty.Topic = "mIRC colours and styles"
	feed(libera, "#styles", []showcase.Line{
		{Min: 1, Sec: 0, Nick: "Ari", Text: "\x02bold\x02, \x1dital\x1dic, \x1funderline\x1f, \x1estrike\x1e and \x02\x1d\x1fall\x0f three plain again"},
		{Min: 1, Sec: 10, Nick: "Kai", Text: "\x0304red\x03 \x0307orange\x03 \x0308yellow\x03 \x0309green\x03 \x0311cyan\x03 \x0312blue\x03 \x0313pink\x03 \x0302,08dark blue on yellow\x03"},
		{Min: 1, Sec: 20, Nick: "Emma", Text: "\x0301,00black on white\x03 \x0300,04white on red\x03 \x16reverse\x16 \x04ff8800hex orange\x0f \x02\x0303,01CI passed\x0f on 4 of 4 runners"},
		{Min: 1, Sec: 30, Nick: "Jonas", Text: "\x0304ERROR\x03 build failed: see https://ci.example.org/run/412 for the \x1flog\x1f"},
		{Min: 1, Sec: 40, Nick: showcase.Nick, Text: "colours wrap with the text: \x0306this long magenta sentence keeps going so that it has to wrap under the message column while staying magenta all the way through the line\x03 done"},
	})
	dev := libera.State.Buffer("#development")
	dev.Topic = showcase.DevelopmentTopic
	feed(libera, "#development", showcase.Development)
	gen := libera.State.Buffer("#general")
	gen.Add(core.Entry{Text: "<Mira> morning all", At: at(2, 0)})
	for i, e := range []struct {
		kind core.EventKind
		text string
	}{{core.EventJoin, "* Lina joined #general"}, {core.EventJoin, "* Noah joined #general"}, {core.EventQuit, "* Theo quit"}, {core.EventJoin, "* Ari joined #general"}, {core.EventPart, "* Sam left #general"}} {
		gen.Add(core.Entry{Text: e.text, At: at(3, i*7), Kind: e.kind})
	}
	gen.Add(core.Entry{Text: "<Emma> welcome back everyone", At: at(4, 0)})
	gen.Add(core.Entry{Text: "* Kai joined #general", At: at(5, 0), Kind: core.EventJoin})
	for i, e := range []struct {
		kind core.EventKind
		text string
	}{{core.EventPart, "* Iris left #general"}, {core.EventQuit, "* Robin quit"}} {
		gen.Add(core.Entry{Text: e.text, At: at(6, i*9), Kind: e.kind})
	}
	libera.State.Buffer("#off-topic")
	feed(libera, "Mira", showcase.Private)
	mira := libera.State.Buffer("Mira")
	mira.Entries[0].Lock, mira.Entries[1].Lock = otr.LockUnverified, otr.LockUnverified
	mira.Entries[2].Lock, mira.Entries[3].Lock = otr.LockVerified, otr.LockVerified
	feed(libera, "Jonas", []showcase.Line{{Min: 30, Nick: "Jonas", Text: "ping"}})
	libera.State.Buffer("Server").Add(core.Entry{Text: "*** Welcome to Libera.Chat", At: at(0, 0)})
	libera.State.Buffer("Server").Add(core.Entry{Text: "Connected to Libera", At: at(0, 1)})
	feed(oftc, "#packaging", showcase.Packaging)
	oftc.State.Buffer("#packaging").Topic = showcase.PackagingTopic

	var members []irc.Member
	for _, m := range showcase.Members {
		members = append(members, irc.Member{Nick: m.Nick, Prefix: m.Prefix})
	}
	libera.State.Roster.ReplaceMembers("#irkki", members)
	libera.State.Roster.ReplaceMembers("#development", members[:6])
	libera.LastSpoke["emma"] = now
	libera.State.Roster.Apply(irc.Message{Command: "AWAY", Prefix: "Kai!k@h", Params: []string{"lunch"}}, showcase.Nick)
	a.loadDemoBouncers(at, nil)
	a.loadDemoInjected()
	a.previewer = demoPreviewer{}
	a.catchUp = catchSettings{enabled: true}
	if os.Getenv("IRKKI_GIO_DEMO_OTR") != "" {
		// Show the OTR controls without libotr: a stand-in connection.
		a.demoOTR = true
		libera.Client = demoOTRClient{}
		libera.State.Buffer("Jonas").Entries[0].Lock = otr.LockUnverified
	}
	if dir := os.Getenv("IRKKI_GIO_DEMO_SCRIPTS"); dir != "" {
		a.startScriptsIn(dir)
	}
	a.searcher = a.demoSearch
	libera.List = &session.ChannelList{Entries: map[string]session.ListedChannel{}}
	for i, c := range []struct {
		name, topic string
		users       int
	}{{"#linux", "Linux discussion", 1840}, {"#python", "Python programming", 1522}, {"#go-nuts", "Go language and tools", 410}, {"##rust", "Rust language", 640}, {"#libera", "Libera.Chat support", 970}, {"#packaging", "Packaging help", 380}, {"#gioui", "Gio immediate-mode GUI", 64}, {"#irkki", "Already joined", 12}} {
		libera.List.Entries[fmt.Sprint(i)] = session.ListedChannel{Name: c.name, Topic: c.topic, Users: c.users}
	}
	// Two bookmarks and a script window, for the Saved and window views.
	if es := libera.State.Buffer("#irkki").Entries; len(es) > 4 {
		a.saved = map[string]struct{}{
			savedKey(libera, "#irkki", es[1]): {},
			savedKey(libera, "#irkki", es[4]): {},
		}
	}
	w := a.openWindow("linkgrab", "Links")
	w.action, w.command = "Clear list", "/linkgrab clear"
	for _, l := range []string{"10:02  https://example.org/meetup/photos  (from Emma in #irkki)", "10:07  https://example.org/docs/learn  (from Jonas in #irkki)", "10:15  https://example.org/changelog  (from rnocx in #development)"} {
		a.printWindow(w, l)
	}
	if os.Getenv("IRKKI_GIO_DEMO_RECOVERY") != "" {
		// A reconnect that got some lines back and left one possible gap, for
		// screenshots of the recovery banner.
		first := libera.State.Buffer("#irkki").Entries[len(libera.State.Buffer("#irkki").Entries)-4]
		libera.Recovery = core.Recovery{Lost: now.Add(-9 * time.Minute), Targets: map[string]*core.RecoveryTarget{
			"#irkki":       {Name: "#irkki", Count: 4, First: first},
			"#development": {Name: "#development", Count: 12, First: libera.State.Buffer("#development").Entries[0]},
			"#general":     {Name: "#general", Missing: true},
		}}
	}
	a.selectBuffer(libera, "#irkki")
	if v := os.Getenv("IRKKI_GIO_DEMO_CONNECTIONS"); v != "" {
		a.demoConnections(v)
	}
	if name := os.Getenv("IRKKI_GIO_DEMO_BUFFER"); name != "" {
		a.selectBuffer(libera, name) // for screenshots of a particular buffer
	}
}

// loadDemoBouncers adds a soju account with two networks and a WeeChat relay
// grouped by server, the way the real session layer lays them out.
func (a *App) loadDemoBouncers(at func(int, int) time.Time, _ any) {
	child := func(parent *network, id, name, state string, ready bool) *network {
		p := core.Profile{ID: parent.ID + "/" + id, ParentID: parent.ID, Name: parent.Profile.Name + " / " + name, Nick: showcase.Nick}
		c := a.netOf(a.mgr.Add(p))
		c.Parent = parent.Network
		c.State.Nick = showcase.Nick
		if num, ok := strings.CutPrefix(id, "soju/"); ok {
			c.Profile.NetworkID, c.Profile.Bouncer = num, "soju"
		}
		c.UpstreamState, c.Ready = state, ready
		c.Status = showcase.Nick + " · upstream " + state
		c.State.Roster.Apply(irc.Message{Command: "005", Params: []string{showcase.Nick, "PREFIX=(qaohv)~&@%+", "supported"}}, showcase.Nick)
		return c
	}
	line := func(n *network, buffer string, min, sec int, nick, text string, unread bool) {
		n.State.Buffer(buffer).Add(core.Entry{Text: "<" + nick + "> " + text, At: at(min, sec), Unread: unread})
	}
	soju := a.netOf(a.mgr.Add(core.Profile{ID: "demo-soju", Name: "Home soju", Address: "bouncer.example:6697", Nick: showcase.Nick, Bouncer: "soju"}))
	soju.Ready, soju.Status = true, showcase.Nick+" · bouncer connected"
	soju.Notice("Server", "Bouncer network: Libera · connected")
	soju.Notice("Server", "Bouncer network: Hackint · connected")
	soju.Notice("Server", "Bouncer network: Rizon · disconnected")
	soju.ShowUpstreams(
		core.DiscoveredNetwork{ID: "1", Name: showcase.Libera, State: "connected", Host: "irc.libera.chat", TLS: true, Nickname: showcase.Nick},
		core.DiscoveredNetwork{ID: "2", Name: "Hackint", State: "connected", Host: "irc.hackint.org", Port: 6697, TLS: true, Nickname: showcase.Nick},
		core.DiscoveredNetwork{ID: "3", Name: "Rizon", State: "disconnected", Host: "irc.rizon.net", Port: 6667, Nickname: showcase.Nick + "_", Error: "dial tcp: connection refused"},
	)
	lib := child(soju, "soju/1", showcase.Libera, "connected", true)
	lib.State.Buffer("#golang").Topic = "The Go programming language"
	line(lib, "#golang", 30, 0, "gopher", "generics landed in so many places by now", false)
	line(lib, "#golang", 31, 0, "ada", showcase.Nick+": the iterator proposal is worth reading", true)
	lib.State.Buffer("#golang").Entries[1].Highlight = true
	hk := child(soju, "soju/2", "Hackint", "connected", true)
	line(hk, "#hackspace", 20, 0, "mate", "club mate restock in progress", true)
	rz := child(soju, "soju/3", "Rizon", "disconnected", false)
	rz.Notice("Server", "Upstream disconnected; the bouncer is retrying")

	relayRoot := a.netOf(a.mgr.Add(core.Profile{ID: "demo-relay", Name: "WeeChat relay", Address: "wss://weechat.example:9001/api", Nick: showcase.Nick, Backend: "weechat"}))
	relayRoot.Ready, relayRoot.Status = true, showcase.Nick+" · relay API 0.4.0"
	relayRoot.Notice("Server", "Connected to WeeChat relay")
	oftc := child(relayRoot, "relay/irc:oftc", "oftc", "connected", true)
	line(oftc, "#packaging-devel", 15, 0, "buildbot", "uploads to unstable are open again", true)
	line(oftc, "#packaging-devel", 16, 0, "nils", "thanks for the heads up", false)
	oftc.State.Buffer("#packaging-devel").Topic = "Packaging development"
	oftc.State.Roster.ReplaceMembers("#packaging-devel", []irc.Member{{Nick: "buildbot", Prefix: "@"}, {Nick: "nils"}, {Nick: showcase.Nick}})
	pm := child(relayRoot, "relay/irc:libera", "libera", "connected", true)
	line(pm, "NickServ", 5, 0, "NickServ", "You are now identified for "+showcase.Nick+".", false)
}

// loadDemoInjected adds an Injected account with two networks, whose manager
// is a list in memory.
func (a *App) loadDemoInjected() {
	root := a.netOf(a.mgr.Add(core.Profile{ID: "demo-injected", Name: "Injected", Address: "injected.example.org:443", Nick: showcase.Nick, Backend: "injected-api"}))
	root.Ready, root.Status = true, "Connected · Injected"
	root.Notice("Server", "Connected to Injected")
	groups := map[string]*session.Network{}
	group := func(id, name, state, buffer, line string) {
		p := core.Profile{ID: root.ID + "/relay/irc:" + name, ParentID: root.ID, Name: "Injected / " + name, Nick: showcase.Nick, Backend: "injected-api"}
		c := a.netOf(a.mgr.Add(p))
		c.Parent, c.State.Nick, c.Ready = root.Network, showcase.Nick, true
		c.Status, c.UpstreamState = "Connected · "+c.Label(), state
		c.State.Buffer(buffer).Add(core.Entry{Text: line, At: demoNow().Add(-20 * time.Minute)})
		groups[id] = c.Network
	}
	group("1", "Ergo", "connected", "#ergo", "<dan> the new release is out")
	group("2", "tilde", "disconnected", "#meta", "<ben> back tomorrow")
	root.ShowInjected(&demoInjected{list: []injected.Network{
		{ID: "1", Name: "Ergo", Host: "irc.ergo.chat", Port: 6697, SSL: true, Nickname: showcase.Nick, SASLUsername: showcase.Nick, HasSASLPassword: true, AutoConnect: true, AutoJoinChannels: []string{"#ergo"}, PerformCommandCount: 2, State: injected.NetworkState{Status: "connected", Nickname: showcase.Nick}},
		{ID: "2", Name: "tilde", Host: "irc.tilde.chat", Port: 6697, SSL: true, Nickname: showcase.Nick + "_t", HasPassword: true, State: injected.NetworkState{Status: "disconnected", LastError: "Closing link: ping timeout"}},
	}}, groups)
}

// demoInjected stands in for the Injected API.
type demoInjected struct {
	mu   sync.Mutex
	list []injected.Network
}

func (d *demoInjected) ListNetworks(context.Context) ([]injected.Network, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.list), nil
}

var errDemo = errors.New("the demo has no server")

func (d *demoInjected) SaveNetwork(context.Context, injected.Network) error { return errDemo }
func (d *demoInjected) DeleteNetwork(context.Context, string) error         { return errDemo }
func (d *demoInjected) ConnectNetwork(context.Context, string) error        { return errDemo }
func (d *demoInjected) DisconnectNetwork(context.Context, string) error     { return errDemo }
func (d *demoInjected) ReconnectNetwork(context.Context, string) error      { return errDemo }

// demoSearch stands in for the saved log: it greps what the demo holds.
func (a *App) demoSearch(spec core.SearchSpec, _ []core.SearchNet) ([]core.SearchHit, error) {
	var hits []core.SearchHit
	for _, n := range a.networks() {
		for _, b := range n.State.Buffers {
			for _, e := range b.Entries {
				l := splitEntry(e)
				if l.Nick == "" || (spec.From != "" && !strings.EqualFold(spec.From, l.Nick)) {
					continue
				}
				if spec.In != "" && !strings.EqualFold(spec.In, b.Name) {
					continue
				}
				if spec.Text != "" && !strings.Contains(strings.ToLower(l.Body), strings.ToLower(spec.Text)) {
					continue
				}
				hits = append(hits, core.SearchHit{Net: n.Profile.Name, Record: history.Record{Buffer: b.Name, At: e.At, Author: l.Nick, Text: l.Body}})
			}
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].Record.At.After(hits[j].Record.At) })
	if len(hits) > core.SearchLimit {
		hits = hits[:core.SearchLimit]
	}
	return hits, nil
}

// demoPreviewer answers link previews without touching the network.
type demoPreviewer struct{}

func (demoPreviewer) Page(_ context.Context, raw string) (*preview.Result, error) {
	return &preview.Result{URL: raw, Title: "Meetup photos", Description: "Pictures from last month's meetup."}, nil
}

func (demoPreviewer) Image(_ context.Context, raw string) (*preview.Result, error) {
	img := image.NewNRGBA(image.Rect(0, 0, 360, 200))
	for y := 0; y < 200; y++ {
		for x := 0; x < 360; x++ {
			img.Set(x, y, color.NRGBA{R: uint8(40 + x/3), G: uint8(120 + y/3), B: 160, A: 255})
		}
	}
	return &preview.Result{URL: raw, Image: img}, nil
}

// demoOTRClient lets the OTR controls be shown in a build without libotr.
type demoOTRClient struct{}

func (demoOTRClient) Close() error                                { return nil }
func (demoOTRClient) Join(string) error                           { return nil }
func (demoOTRClient) JoinKey(string, string) error                { return nil }
func (demoOTRClient) Part(string, string) error                   { return nil }
func (demoOTRClient) Nick(string) error                           { return nil }
func (demoOTRClient) Whois(string) error                          { return nil }
func (demoOTRClient) Topic(string) error                          { return nil }
func (demoOTRClient) SetTopic(string, string) error               { return nil }
func (demoOTRClient) List() error                                 { return nil }
func (demoOTRClient) Away(string) error                           { return nil }
func (demoOTRClient) SendChat(string, string, bool) (bool, error) { return false, nil }
func (demoOTRClient) Tool(irc.ToolAction) error                   { return nil }
func (demoOTRClient) TypingSupported() bool                       { return false }
func (demoOTRClient) Typing(string, string) error                 { return nil }
func (demoOTRClient) ReadCommand() string                         { return "" }
func (demoOTRClient) ReadMarker(string, time.Time) error          { return nil }

func (demoOTRClient) OTRRequire(string) {}
func (demoOTRClient) OTRControl(peer, op, _ string) ([]string, error) {
	return []string{"demo: " + op + " with " + peer}, nil
}
func (demoOTRClient) OTRLock(string) otr.Lock { return otr.LockVerified }

// OTRSession gives the demo one verified and one unverified conversation.
func (demoOTRClient) OTRSession(peer string) (otr.Lock, bool) {
	switch strings.ToLower(peer) {
	case "mira":
		return otr.LockVerified, true
	case "jonas":
		return otr.LockUnverified, true
	}
	return otr.LockNone, false
}

// demoConnections opens the Connections window on a spread of states, for
// screenshots. what is "1" for the first profile, "new" for a new connection,
// or a profile id. IRKKI_GIO_DEMO_CONNTAB (0-4) picks the tab and
// IRKKI_GIO_DEMO_FILTER fills the filter.
func (a *App) demoConnections(what string) {
	efnet := a.netOf(a.mgr.Network("demo-efnet"))
	efnet.ShowRetry(12*time.Second, 3, false)
	rizon := a.netOf(a.mgr.Add(core.Profile{ID: "demo-rizon", Name: "Rizon", Address: "irc.rizon.net:6697", Nick: showcase.Nick, Reconnect: true}))
	rizon.ShowRetry(0, 5, true)
	a.mgr.Add(core.Profile{ID: "demo-relay-laptop", Name: "Laptop relay", Address: "wss://relay.example:9001/api", Nick: showcase.Nick, Backend: "weechat", RememberPassword: true})
	a.mgr.Add(core.Profile{ID: "demo-znc", Name: "Work ZNC", Address: "znc.example.org:6697", Nick: showcase.Nick + "_w", Bouncer: "znc", SASLUser: showcase.Nick, ConnectOnStart: true})
	switch what {
	case "1":
		a.openConnect("")
		a.selectConn("demo-libera")
	case "new":
		a.openConnect("")
		a.newConn()
	default:
		a.openConnect(what)
	}
	if t := os.Getenv("IRKKI_GIO_DEMO_CONNTAB"); t != "" {
		a.connect.tab = int(t[0] - '0')
	}
	if q := os.Getenv("IRKKI_GIO_DEMO_FILTER"); q != "" {
		a.connect.filter.SetText(q)
	}
	if d := os.Getenv("IRKKI_GIO_DEMO_UPSTREAM"); d != "" {
		// A dialog of the soju network list: add, edit or remove.
		soju := a.netOf(a.mgr.Network("demo-soju"))
		switch d {
		case "add":
			a.openUpstreamEditor(soju, "")
		case "edit":
			a.openUpstreamEditor(soju, "3")
		case "remove":
			a.confirmRemoveUpstream(soju, "3")
		}
	}
	if d := os.Getenv("IRKKI_GIO_DEMO_INJECTED"); d != "" {
		// The add, edit or remove dialog of an Injected network.
		root := a.netOf(a.mgr.Network("demo-injected"))
		switch d {
		case "add":
			a.openInjectedEditor(root, "")
		case "edit":
			a.openInjectedEditor(root, "1")
		case "remove":
			a.confirmRemoveInjected(root, "2")
		}
	}
	if os.Getenv("IRKKI_GIO_DEMO_CONNERR") != "" {
		a.connect.form.nick.SetText("bad nick")
		a.connect.form.port.SetText("99999")
	}
}
