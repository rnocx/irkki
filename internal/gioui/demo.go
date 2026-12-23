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
)

// loadDemo fills the window with two fake networks, for screenshots and for
// trying the interface without an IRC server. It never opens a connection.
func (a *App) loadDemo() {
	y, mo, day := time.Now().Date()
	now := time.Date(y, mo, day, 11, 0, 0, 0, time.Local)
	libera := a.netOf(a.mgr.Add(core.Profile{ID: "demo-libera", Name: "Libera", Address: "irc.libera.chat:6697", Nick: "alex", Reconnect: true}))
	oftc := a.netOf(a.mgr.Add(core.Profile{ID: "demo-oftc", Name: "OFTC", Address: "irc.oftc.net:6697", Nick: "alex", Reconnect: true}))
	// Saved but offline: these stay out of the sidebar and show up in the
	// Connections window only.
	a.mgr.Add(core.Profile{ID: "demo-snoonet", Name: "Snoonet", Address: "irc.snoonet.org:6697", Nick: "alex", Reconnect: true})
	a.mgr.Add(core.Profile{ID: "demo-efnet", Name: "EFnet", Address: "irc.efnet.org:6667", Nick: "alex"})
	for _, n := range []*network{libera, oftc} {
		n.Ready = true
		n.Status = "alex · connected"
		n.State.Nick = "alex"
		n.State.Roster.Apply(irc.Message{Command: "005", Params: []string{"alex", "PREFIX=(qaohv)~&@%+", "supported"}}, "alex")
	}
	at := func(min int, sec int) time.Time {
		return now.Add(-time.Hour).Add(time.Duration(min)*time.Minute + time.Duration(sec)*time.Second)
	}
	// Keepalive samples for /netstatus: a slow start, a missed reply, a spike.
	for i, rtt := range []int{48, 52, 47, 61, 55, 310, 0, 58, 49, 46, 51, 87, 54, 50} {
		libera.demoPing = append(libera.demoPing, irc.PingSample{At: now.Add(time.Duration(i-14) * 30 * time.Second), RTT: time.Duration(rtt) * time.Millisecond, Missed: rtt == 0})
		oftc.demoPing = append(oftc.demoPing, irc.PingSample{At: now.Add(time.Duration(i-14) * 30 * time.Second), RTT: time.Duration(rtt+90) * time.Millisecond, Missed: false})
	}
	type msg struct {
		min, sec int
		nick     string
		text     string
		unread   bool
		hl       bool
	}
	irkki := []msg{
		{42, 0, "Mira", "The desktop app is starting to feel like its own thing.", false, false},
		{42, 13, "alex", "Keep the chat dense though. It's still IRC.", false, false},
		{42, 26, "Jonas", "Agreed. Small controls, more conversation.", false, false},
		{42, 39, "Emma", "The sidebar feels much quieter now.", false, false},
		{42, 52, "Kai", "Can I still collapse each network separately?", false, false},
		{43, 5, "alex", "Yes, and resize both side panels.", false, false},
		{43, 18, "Mira", "Nice. I switch between Libera and OFTC all day.", false, false},
		{43, 31, "Noah", "Private messages should use the whole chat width.", false, false},
		{43, 44, "alex", "The member list stays hidden in private messages.", false, false},
		{43, 57, "Lina", "Perfect.", false, false},
		{44, 10, "Jonas", "Tab completion cycles through the matching nicks now.", false, false},
		{44, 23, "Kai", "And Shift+Tab goes backwards?", false, false},
		{44, 36, "alex", "Yep. It works in the middle of a message too.", false, false},
		{44, 49, "Emma", "This is a good balance: modern frame, IRC transcript.", false, false},
		{45, 2, "Mira", "Exactly. No bubbles and no giant message blocks.", false, false},
		{45, 15, "Sam", "The timestamps make busy channels easier to follow.", false, false},
		{45, 28, "alex", "Fonts and themes are still customizable.", false, false},
		{45, 41, "Ari", "I like this mint accent.", false, false},
		{45, 54, "Jonas", "A longer line should wrap under the message body, keeping the timestamp and nickname columns aligned even when you resize the window or switch to another font.", false, false},
		{46, 7, "Kai", "Can we keep the rank headings tight as well?", false, false},
		{46, 20, "alex", "Small padding, one heading row, then the names.", false, false},
		{46, 33, "Iris", "Much better use of space.", false, false},
		{46, 46, "Mira", "I'll try it with my other theme next.", false, false},
		{46, 52, "Kai", "Notes are at https://irkki.example.org/docs/desktop-client if anyone wants them.", false, false},
		{46, 59, "Emma", "alex: This is the direction I was hoping for.", true, true},
		{47, 12, "alex", "Great. Let's keep polishing this version.", true, false},
		{47, 25, "Theo", "Compact where it matters.", true, false},
		{47, 38, "Robin", "And a proper desktop feel around it.", true, false},
	}
	feed := func(n *network, buffer string, lines []msg) {
		b := n.State.Buffer(buffer)
		for _, m := range lines {
			b.Add(core.Entry{Text: "<" + m.nick + "> " + m.text, At: at(m.min, m.sec), Unread: m.unread, Highlight: m.hl})
		}
	}
	feed(libera, "#irkki", irkki)
	b := libera.State.Buffer("#irkki")
	b.Topic = "A calmer place to build something good."
	b.Add(core.Entry{Text: "* Theo joined #irkki", At: at(41, 50), Kind: core.EventJoin})
	b.Add(core.Entry{Text: "* Sam sets mode +v Theo", At: at(41, 55), Kind: core.EventMode})
	b.Add(core.Entry{Text: "* Robin waves hello", At: at(47, 40), Unread: true})
	b.Entries[len(b.Entries)-1].Unread = true

	// IRC colour and style codes, for the formatting screenshot.
	sty := libera.State.Buffer("#styles")
	sty.Topic = "mIRC colours and styles"
	feed(libera, "#styles", []msg{
		{1, 0, "Ari", "\x02bold\x02, \x1dital\x1dic, \x1funderline\x1f, \x1estrike\x1e and \x02\x1d\x1fall\x0f three plain again", false, false},
		{1, 10, "Kai", "\x0304red\x03 \x0307orange\x03 \x0308yellow\x03 \x0309green\x03 \x0311cyan\x03 \x0312blue\x03 \x0313pink\x03 \x0302,08dark blue on yellow\x03", false, false},
		{1, 20, "Emma", "\x0301,00black on white\x03 \x0300,04white on red\x03 \x16reverse\x16 \x04ff8800hex orange\x0f \x02\x0303,01CI passed\x0f on 4 of 4 runners", false, false},
		{1, 30, "Jonas", "\x0304ERROR\x03 build failed: see https://ci.example.org/run/412 for the \x1flog\x1f", false, false},
		{1, 40, "alex", "colours wrap with the text: \x0306this long magenta sentence keeps going so that it has to wrap under the message column while staying magenta all the way through the line\x03 done", false, false},
	})
	dev := libera.State.Buffer("#development")
	dev.Topic = "Build, review, ship"
	var devLines []msg
	for i := 0; i < 12; i++ {
		devLines = append(devLines, msg{50 + (i*10)/60, (i * 10) % 60, []string{"Kai", "Jonas", "Emma", "Sam"}[i%4], "CI is green on the gio-ui branch (run " + string(rune('A'+i)) + ").", true, i == 7})
	}
	feed(libera, "#development", devLines)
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
	feed(libera, "Mira", []msg{{20, 0, "Mira", "Did you see the new layout?", false, false}, {20, 30, "alex", "Yes, it looks great.", false, false},
		{21, 0, "Mira", "I turned on OTR for this chat.", false, false}, {21, 20, "alex", "Verified the fingerprint over the phone.", false, false}})
	mira := libera.State.Buffer("Mira")
	mira.Entries[0].Lock, mira.Entries[1].Lock = otr.LockUnverified, otr.LockUnverified
	mira.Entries[2].Lock, mira.Entries[3].Lock = otr.LockVerified, otr.LockVerified
	feed(libera, "Jonas", []msg{{30, 0, "Jonas", "ping", false, false}})
	libera.State.Buffer("Server").Add(core.Entry{Text: "*** Welcome to Libera.Chat", At: at(0, 0)})
	libera.State.Buffer("Server").Add(core.Entry{Text: "Connected to Libera", At: at(0, 1)})
	feed(oftc, "#debian", []msg{{10, 0, "dpkg", "Reminder: the freeze starts next week.", true, false}})
	oftc.State.Buffer("#debian").Topic = "Debian support"

	members := []irc.Member{
		{Nick: "Mira", Prefix: "~"}, {Nick: "Emma", Prefix: "@"}, {Nick: "Jonas", Prefix: "@"},
		{Nick: "Kai", Prefix: "+"}, {Nick: "alex"}, {Nick: "Ari"}, {Nick: "Iris"}, {Nick: "Lina"},
		{Nick: "Noah"}, {Nick: "Robin"}, {Nick: "Sam"}, {Nick: "Theo"},
	}
	libera.State.Roster.ReplaceMembers("#irkki", members)
	libera.State.Roster.ReplaceMembers("#development", members[:6])
	libera.LastSpoke["emma"] = now
	libera.State.Roster.Apply(irc.Message{Command: "AWAY", Prefix: "Kai!k@h", Params: []string{"lunch"}}, "alex")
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
	}{{"#linux", "Linux discussion", 1840}, {"#python", "Python programming", 1522}, {"#go-nuts", "Go language and tools", 410}, {"##rust", "Rust language", 640}, {"#libera", "Libera.Chat support", 970}, {"#debian", "Debian support", 380}, {"#gioui", "Gio immediate-mode GUI", 64}, {"#irkki", "Already joined", 12}} {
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
	for _, l := range []string{"10:02  https://go.dev/blog/go1.26  (from Emma in #irkki)", "10:07  https://gioui.org/doc/learn  (from Jonas in #irkki)", "10:15  https://example.org/changelog  (from alex in #development)"} {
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

type demoMsg = struct {
	min, sec int
	nick     string
	text     string
	unread   bool
	hl       bool
}

// loadDemoBouncers adds a soju account with two networks and a WeeChat relay
// grouped by server, the way the real session layer lays them out.
func (a *App) loadDemoBouncers(at func(int, int) time.Time, _ any) {
	child := func(parent *network, id, name, state string, ready bool) *network {
		p := core.Profile{ID: parent.ID + "/" + id, ParentID: parent.ID, Name: parent.Profile.Name + " / " + name, Nick: "alex"}
		c := a.netOf(a.mgr.Add(p))
		c.Parent = parent.Network
		c.State.Nick = "alex"
		if num, ok := strings.CutPrefix(id, "soju/"); ok {
			c.Profile.NetworkID, c.Profile.Bouncer = num, "soju"
		}
		c.UpstreamState, c.Ready = state, ready
		c.Status = "alex · upstream " + state
		c.State.Roster.Apply(irc.Message{Command: "005", Params: []string{"alex", "PREFIX=(qaohv)~&@%+", "supported"}}, "alex")
		return c
	}
	line := func(n *network, buffer string, min, sec int, nick, text string, unread bool) {
		n.State.Buffer(buffer).Add(core.Entry{Text: "<" + nick + "> " + text, At: at(min, sec), Unread: unread})
	}
	soju := a.netOf(a.mgr.Add(core.Profile{ID: "demo-soju", Name: "Home soju", Address: "bouncer.home:6697", Nick: "alex", Bouncer: "soju"}))
	soju.Ready, soju.Status = true, "alex · bouncer connected"
	soju.Notice("Server", "Bouncer network: Libera · connected")
	soju.Notice("Server", "Bouncer network: Hackint · connected")
	soju.Notice("Server", "Bouncer network: Rizon · disconnected")
	soju.ShowUpstreams(
		core.DiscoveredNetwork{ID: "1", Name: "Libera", State: "connected", Host: "irc.libera.chat", TLS: true, Nickname: "alex"},
		core.DiscoveredNetwork{ID: "2", Name: "Hackint", State: "connected", Host: "irc.hackint.org", Port: 6697, TLS: true, Nickname: "alex"},
		core.DiscoveredNetwork{ID: "3", Name: "Rizon", State: "disconnected", Host: "irc.rizon.net", Port: 6667, Nickname: "alex_", Error: "dial tcp: connection refused"},
	)
	lib := child(soju, "soju/1", "Libera", "connected", true)
	lib.State.Buffer("#golang").Topic = "The Go programming language"
	line(lib, "#golang", 30, 0, "gopher", "generics landed in so many places by now", false)
	line(lib, "#golang", 31, 0, "ada", "alex: the iterator proposal is worth reading", true)
	lib.State.Buffer("#golang").Entries[1].Highlight = true
	hk := child(soju, "soju/2", "Hackint", "connected", true)
	line(hk, "#c-base", 20, 0, "mate", "club mate restock in progress", true)
	rz := child(soju, "soju/3", "Rizon", "disconnected", false)
	rz.Notice("Server", "Upstream disconnected; the bouncer is retrying")

	relayRoot := a.netOf(a.mgr.Add(core.Profile{ID: "demo-relay", Name: "WeeChat relay", Address: "wss://weechat.home:9001/api", Nick: "alex", Backend: "weechat"}))
	relayRoot.Ready, relayRoot.Status = true, "alex · relay API 0.4.0"
	relayRoot.Notice("Server", "Connected to WeeChat relay")
	oftc := child(relayRoot, "relay/irc:oftc", "oftc", "connected", true)
	line(oftc, "#debian-devel", 15, 0, "dpkg", "uploads to unstable are open again", true)
	line(oftc, "#debian-devel", 16, 0, "zeha", "thanks for the heads up", false)
	oftc.State.Buffer("#debian-devel").Topic = "Debian development"
	oftc.State.Roster.ReplaceMembers("#debian-devel", []irc.Member{{Nick: "dpkg", Prefix: "@"}, {Nick: "zeha"}, {Nick: "alex"}})
	pm := child(relayRoot, "relay/irc:libera", "libera", "connected", true)
	line(pm, "NickServ", 5, 0, "NickServ", "You are now identified for alex.", false)
}

// loadDemoInjected adds an Injected account with two networks, whose manager
// is a list in memory.
func (a *App) loadDemoInjected() {
	root := a.netOf(a.mgr.Add(core.Profile{ID: "demo-injected", Name: "Injected", Address: "injected-irc.com:443", Nick: "alex", Backend: "injected-api"}))
	root.Ready, root.Status = true, "Connected · Injected"
	root.Notice("Server", "Connected to Injected")
	groups := map[string]*session.Network{}
	group := func(id, name, state, buffer, line string) {
		p := core.Profile{ID: root.ID + "/relay/irc:" + name, ParentID: root.ID, Name: "Injected / " + name, Nick: "alex", Backend: "injected-api"}
		c := a.netOf(a.mgr.Add(p))
		c.Parent, c.State.Nick, c.Ready = root.Network, "alex", true
		c.Status, c.UpstreamState = "Connected · "+c.Label(), state
		c.State.Buffer(buffer).Add(core.Entry{Text: line, At: time.Now().Add(-20 * time.Minute)})
		groups[id] = c.Network
	}
	group("1", "Ergo", "connected", "#ergo", "<dan> the new release is out")
	group("2", "tilde", "disconnected", "#meta", "<ben> back tomorrow")
	root.ShowInjected(&demoInjected{list: []injected.Network{
		{ID: "1", Name: "Ergo", Host: "irc.ergo.chat", Port: 6697, SSL: true, Nickname: "alex", SASLUsername: "alex", HasSASLPassword: true, AutoConnect: true, AutoJoinChannels: []string{"#ergo"}, PerformCommandCount: 2, State: injected.NetworkState{Status: "connected", Nickname: "alex"}},
		{ID: "2", Name: "tilde", Host: "irc.tilde.chat", Port: 6697, SSL: true, Nickname: "alex_t", HasPassword: true, State: injected.NetworkState{Status: "disconnected", LastError: "Closing link: ping timeout"}},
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
	return &preview.Result{URL: raw, Title: "Irkki desktop client", Description: "How the Gio-based desktop client is laid out: a calm sidebar, a dense IRC transcript, and a few well-placed controls."}, nil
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
	rizon := a.netOf(a.mgr.Add(core.Profile{ID: "demo-rizon", Name: "Rizon", Address: "irc.rizon.net:6697", Nick: "alex", Reconnect: true}))
	rizon.ShowRetry(0, 5, true)
	a.mgr.Add(core.Profile{ID: "demo-relay-laptop", Name: "Laptop relay", Address: "wss://relay.lan:9001/api", Nick: "alex", Backend: "weechat", RememberPassword: true})
	a.mgr.Add(core.Profile{ID: "demo-znc", Name: "Work ZNC", Address: "znc.example.org:6697", Nick: "alex_w", Bouncer: "znc", SASLUser: "alex", ConnectOnStart: true})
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
