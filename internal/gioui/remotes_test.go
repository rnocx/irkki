//go:build cgo && !ci && !noweb

package gioui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/relayapi"
	"github.com/rnocx/irkki/internal/remote"
	"github.com/rnocx/irkki/internal/webbridge"
)

const relayTestPassword = "fixture password"

type relayTestHost struct {
	*webbridge.Feed
	sent chan webbridge.Send
	acts chan webbridge.Action
	// changes are what the host was asked to do to itself.
	changes chan string
}

func (h relayTestHost) Whois(_ context.Context, a webbridge.Action) ([]string, error) {
	return []string{a.Name + " is here\nsecond"}, nil
}

func (h relayTestHost) Act(_ context.Context, a webbridge.Action) error {
	h.acts <- a
	return nil
}

func (h relayTestHost) Send(_ context.Context, s webbridge.Send) error {
	if s.Text == "long" && !s.Confirmed {
		return webbridge.ErrConfirm
	}
	h.sent <- s
	return nil
}

// relayApp is an app with an open password file and a relay sharing #go.
func relayApp(t *testing.T) (*App, relayTestHost, *relayapi.Server) {
	t.Helper()
	a, _ := clockApp(t)
	v := credentials.NewVault(filepath.Join(t.TempDir(), "credentials.enc"))
	v.SetKDF(credentials.KDF{Time: 1, Memory: 8, Threads: 1})
	if err := v.Create("a long master password"); err != nil {
		t.Fatal(err)
	}
	a.store, a.vault = v, v
	h := relayTestHost{webbridge.NewFeed(), make(chan webbridge.Send, 16), make(chan webbridge.Action, 16), make(chan string, 16)}
	t.Cleanup(h.Close)
	h.Publish([]webbridge.Network{{ID: 1, Name: "alpha", Buffers: []webbridge.Buffer{
		{ID: 2, Target: 4, Name: "#go", OwnNick: "me", Members: []webbridge.Member{{Nick: "ann"}}},
	}}})
	s, err := relayapi.Start(relayapi.Config{Address: "127.0.0.1:0", Queries: true, Access: relayapi.Access{Commands: true, Moderate: true, OTR: true},
		Verify: func(p string) bool { return p == relayTestPassword }}, h)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Stop)
	t.Cleanup(a.mgr.Shutdown)
	return a, h, s
}

func until(t *testing.T, a *App, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		a.mgr.Lock()
		ok := done()
		a.mgr.Unlock()
		if ok {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// openChannel saves the relay, connects it and selects #go.
func openChannel(t *testing.T, a *App, url string) *network {
	t.Helper()
	if err := remote.Save(a.store, "home", remote.Login{URL: url, Password: relayTestPassword, AllowPlain: true}); err != nil {
		t.Fatal(err)
	}
	a.mgr.Lock()
	a.submit("/remote connect home")
	a.mgr.Unlock()
	var alpha *network
	until(t, a, "the channel", func() bool {
		for _, n := range a.networks() {
			if n.Parent != nil && n.HasChat("#go") {
				alpha = n
			}
		}
		return alpha != nil
	})
	a.mgr.Lock()
	a.selectBuffer(alpha, "#go")
	a.mgr.Unlock()
	return alpha
}

func sent(t *testing.T, h relayTestHost) webbridge.Send {
	t.Helper()
	select {
	case s := <-h.sent:
		return s
	case <-time.After(3 * time.Second):
		t.Fatal("nothing sent")
		return webbridge.Send{}
	}
}

func TestRelayBufferCommands(t *testing.T) {
	a, h, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	before, err := os.ReadFile(configPath(t))
	if err != nil {
		t.Fatal(err)
	}
	a.mgr.Lock()
	connections := len(a.mgr.Nets)
	for _, line := range []string{"/server add x irc.example.org", "/relay start", "/remote add other https://x.example", "/remote remove home",
		"/remote autoconnect home on", "/ignore ann", "/list", "/web start", "/raw QUIT", "/nonsense"} {
		a.submit(line)
	}
	if len(a.mgr.Nets) != connections || a.prompt != nil {
		t.Error("a refused command did something")
	}
	a.submit("hello there")
	a.mgr.Unlock()
	a.saves.wait()
	if got := sent(t, h); got.Target != 4 || got.Text != "hello there" {
		t.Fatal(got)
	}
	select {
	case got := <-h.sent:
		t.Fatal("also sent", got)
	default:
	}
	if after, _ := os.ReadFile(configPath(t)); string(after) != string(before) {
		t.Fatalf("configuration changed:\n%s", after)
	}
	_ = alpha
}

func configPath(t *testing.T) string {
	t.Helper()
	path, err := core.ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRelayConfirm(t *testing.T) {
	a, h, s := relayApp(t)
	openChannel(t, a, s.URL)
	a.mgr.Lock()
	a.submit("long")
	a.mgr.Unlock()
	until(t, a, "the question", func() bool { return a.prompt != nil })
	a.mgr.Lock()
	a.closePrompt(true)
	if a.input.Text() != "long" {
		t.Error("cancelled text lost", a.input.Text())
	}
	a.input.SetText("")
	a.submit("long")
	a.mgr.Unlock()
	until(t, a, "the question", func() bool { return a.prompt != nil })
	a.mgr.Lock()
	a.submitPrompt()
	a.mgr.Unlock()
	if got := sent(t, h); got.Text != "long" || !got.Confirmed {
		t.Fatal(got)
	}
}

// A relay is never written to the configuration as a connection, and only the
// desktop's own list connects it at start.
func TestRelayIsNotAProfile(t *testing.T) {
	a, _, s := relayApp(t)
	openChannel(t, a, s.URL)
	a.mgr.Lock()
	a.openConnect("remote:home")
	if _, listed := a.connRow("remote:home"); listed {
		t.Error("relay listed as a connection")
	}
	a.commitProfile(core.Profile{}, remote.Profile("home", remote.Login{URL: s.URL, Password: relayTestPassword}), "", "", false, nil)
	a.closeConnect()
	a.mgr.Unlock()
	syncNow(a)
	if profiles := savedProfiles(t, a); len(profiles) != 0 {
		t.Fatal("saved", profiles)
	}
	data, _ := os.ReadFile(configPath(t))
	if strings.Contains(string(data), relayTestPassword) || strings.Contains(string(data), s.URL) {
		t.Fatalf("relay login in the configuration:\n%s", data)
	}
	a.mgr.Lock()
	a.submit("/remote disconnect home")
	a.mgr.Unlock()
	cfg, _ := core.LoadConfig()
	cfg.RemoteAutoconnect["home"] = true // the terminal client's own setting
	a.mgr.Lock()
	if a.startRemotes(cfg) != 0 {
		t.Error("connected on the terminal's setting")
	}
	a.mgr.Unlock()
}

func TestRelayWindow(t *testing.T) {
	a, _, s := relayApp(t)
	a.mgr.Lock()
	a.openRelays("")
	fields := a.dlg.rows
	fields[1].ed.SetText("Home")
	fields[2].ed.SetText(s.URL)
	fields[3].ed.SetText(relayTestPassword)
	fields[4].check.Value = true
	fields[5].check.Value = true
	save := a.dlg.actions[len(a.dlg.actions)-1]
	save.run()
	if a.dlg != nil {
		t.Error("window still open")
	}
	a.mgr.Unlock()
	until(t, a, "the connection", func() bool {
		return slices.ContainsFunc(a.networks(), func(n *network) bool { return n.Parent != nil && n.HasChat("#go") })
	})
	a.saves.wait()
	cfg, err := core.LoadConfig()
	if err != nil && !core.MissingProfiles(err) {
		t.Fatal(err)
	}
	if cfg.Desktop == nil || !slices.Equal(cfg.Desktop.RemoteAutoconnect, []string{"home"}) || cfg.RemoteAutoconnect["home"] {
		t.Fatal("autoconnect", cfg.RemoteAutoconnect, cfg.Desktop)
	}
	// Removing takes the password with it.
	done := make(chan error, 1)
	a.mgr.Lock()
	a.removeRemote("home", func(err error) { done <- err })
	a.mgr.Unlock()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("not removed")
	}
	if _, err := a.store.Get(remote.Key("home")); !errors.Is(err, credentials.ErrNotFound) {
		t.Fatal("password left", err)
	}
}

// A message refused for starting with a slash must not come back as a command,
// and /disconnect must win over a connection still being set up.
func TestRelayRefusedTextAndDisconnect(t *testing.T) {
	a, h, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	a.mgr.Lock()
	a.submit("//disconnect")
	if a.input.Text() != "//disconnect" {
		t.Error("put back as", a.input.Text())
	}
	a.input.SetText("")
	a.submit("/reconnect")
	a.submit("/disconnect")
	a.mgr.Unlock()
	a.saves.wait()
	time.Sleep(300 * time.Millisecond)
	a.mgr.Lock()
	if owner := a.remoteNetwork("home"); owner.Listed() {
		t.Error("connected again", owner.Status)
	}
	a.mgr.Unlock()
	select {
	case got := <-h.sent:
		t.Fatal("sent", got)
	default:
	}
	_ = alpha
	// Removing the relay takes its networks and their counts with it.
	done := make(chan error, 1)
	a.mgr.Lock()
	a.removeRemote("home", func(err error) { done <- err })
	a.mgr.Unlock()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	a.mgr.Lock()
	if len(a.mgr.Nets) != 0 {
		t.Error("networks left", len(a.mgr.Nets))
	}
	a.mgr.Unlock()
}

// Everything that waits for the password file hears the outcome, and a second
// prompt waits its turn.
func TestPromptsWaitTheirTurn(t *testing.T) {
	a, _ := clockApp(t)
	v := credentials.NewVault(filepath.Join(t.TempDir(), "credentials.enc"))
	v.SetKDF(credentials.KDF{Time: 1, Memory: 8, Threads: 1})
	if err := v.Create("a long master password"); err != nil {
		t.Fatal(err)
	}
	v.Lock()
	var heard []bool
	cancelled := false
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.unlockVault(v, func(ok bool) { heard = append(heard, ok) })
	a.unlockVault(v, func(ok bool) { heard = append(heard, ok) })
	a.openPrompt(&promptState{title: "other", cancelled: func() { cancelled = true }})
	if a.prompt == nil || a.prompt.title == "other" {
		t.Fatal("the unlock prompt was replaced")
	}
	a.closePrompt(true)
	if !slices.Equal(heard, []bool{false, false}) || a.prompt == nil || a.prompt.title != "other" {
		t.Fatal(heard, a.prompt)
	}
	a.closePrompt(true)
	if !cancelled || a.prompt != nil {
		t.Fatal("second prompt")
	}
}

func TestRelayPasteLines(t *testing.T) {
	if got, ok := relayLines([]string{"a\tb"}); !ok || got[0] != "a    b" {
		t.Fatal(got, ok)
	}
	for _, line := range []string{"/quit", "  /part", "\x02bold"} {
		if _, ok := relayLines([]string{"fine", line}); ok {
			t.Fatalf("%q accepted", line)
		}
	}
}

// A refused paste recalled from history is text, not the command it looks like.
func TestRelayRefusedPasteStaysText(t *testing.T) {
	a, h, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	a.mgr.Lock()
	a.sendPaste([]string{"/part", "foo"}, shareTarget{n: alpha, name: "#go"})
	history := alpha.view("#go").history
	recalled := history[len(history)-1]
	a.submit(strings.ReplaceAll(recalled, "\n", " "))
	a.mgr.Unlock()
	time.Sleep(200 * time.Millisecond)
	select {
	case got := <-h.sent:
		t.Fatal("sent", got)
	default:
	}
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if !strings.HasPrefix(recalled, "//") || !alpha.HasChat("#go") {
		t.Fatalf("recalled %q", recalled)
	}
}

// A half-written message comes back to its chat after the host restarts, held
// until a second Enter, and never lands in history.
func TestRelayDraftSurvivesHostRestart(t *testing.T) {
	a, h, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	a.mgr.Lock()
	a.input.SetText("half a thought")
	a.mgr.Unlock()
	address := strings.TrimPrefix(s.URL, "http://")
	s.Stop()
	next, err := relayapi.Start(relayapi.Config{Address: address, Verify: func(p string) bool { return p == relayTestPassword }}, h)
	if err != nil {
		t.Skip("the address was not free again:", err)
	}
	t.Cleanup(next.Stop)
	a.mgr.Lock()
	a.submit("/remote connect home")
	a.mgr.Unlock()
	var fresh *network
	until(t, a, "the draft back", func() bool {
		for _, n := range a.networks() {
			if n.Parent != nil && n.Network != alpha.Network && n.HasChat("#go") && n.view("#go").draft == "half a thought" {
				fresh = n
			}
		}
		return fresh != nil
	})
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if !fresh.view("#go").held || slices.Contains(a.remoteNetwork("home").view("Server").history, "half a thought") {
		t.Fatal("not held, or in history")
	}
}

// A command whose chat went away comes back without running on the first
// Enter, and one that two chats could take is dropped.
func TestRelayCommandDraft(t *testing.T) {
	a, h, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	share := func(names ...string) {
		var buffers []webbridge.Buffer
		ids := map[string]uint64{"#go": 2, "#other": 3}
		for _, name := range names {
			buffers = append(buffers, webbridge.Buffer{ID: ids[name], Target: ids[name] + 2, Name: name, OwnNick: "me"})
		}
		h.Publish([]webbridge.Network{{ID: 1, Name: "alpha", Buffers: buffers}})
	}
	a.mgr.Lock()
	a.input.SetText("/topic new")
	a.mgr.Unlock()
	share("#other")
	until(t, a, "the loss", func() bool { return !alpha.HasChat("#go") })
	a.mgr.Lock()
	if a.input.Text() != "" || a.sel.name != "Server" {
		t.Error("left behind", a.sel.name, a.input.Text())
	}
	a.mgr.Unlock()
	share("#other", "#go")
	until(t, a, "the return", func() bool { return a.sel.name == "#go" && a.input.Text() == "/topic new" })
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if !a.holdRebound() || a.holdRebound() {
		t.Error("the first Enter wasn't held")
	}
}

// Chat commands reach the host bound to the chat they were typed in.
func TestRelayChatCommands(t *testing.T) {
	a, h, s := relayApp(t)
	openChannel(t, a, s.URL)
	for line, kind := range map[string]string{"/op ANN": "op", "/kick ann be nice": "kick", "/mode +m": "mode", "/notice ann hi": "notice", "/invite bob": "invite"} {
		a.mgr.Lock()
		a.submit(line)
		a.mgr.Unlock()
		select {
		case got := <-h.acts:
			if got.Kind != kind || got.Target != 4 || (kind == "op" || kind == "kick") && got.Name != "ann" {
				t.Errorf("%s: %+v", line, got)
			}
		case <-time.After(3 * time.Second):
			a.mgr.Lock()
			defer a.mgr.Unlock()
			t.Fatal(line, "not sent", a.sel.net.State.Buffer("#go").Lines)
		}
	}
}

// Text whose chat changed on the host goes to the relay's history, never into
// the box of whatever has the name now.
func TestRelayFailedSendAndInsertAfterRename(t *testing.T) {
	a, h, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	// The relay keeps its own row, with its Server buffer, while the window is hidden.
	a.mgr.Lock()
	a.hideRows.irkki = true
	a.mgr.Unlock()
	a.mgr.Lock()
	target := a.targetFor(alpha, "#go")
	a.mgr.Unlock()
	h.Publish([]webbridge.Network{{ID: 1, Name: "alpha", Buffers: []webbridge.Buffer{
		{ID: 2, Target: 9, Name: "#go", OwnNick: "me"},
	}}})
	until(t, a, "the new chat", func() bool { return alpha.GuestBinding("#go") == 9 })
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.input.SetText("")
	if a.insertDraft(target, "a link") || a.input.Text() != "" {
		t.Error("inserted into another chat", a.input.Text())
	}
	a.guestSend(alpha, "#go", "secret for go", false, target.bound)
	kept := a.netOf(alpha.Parent).view("Server").history
	if a.input.Text() != "" || len(kept) == 0 || kept[len(kept)-1] != "secret for go" {
		t.Error(a.input.Text(), kept)
	}
}

// A link that drops keeps a failed line in its own chat, and closing while
// offline says the chat is still open.
func TestRelaySendAndCloseWhileOffline(t *testing.T) {
	a, _, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	s.Stop()
	until(t, a, "the drop", func() bool { return !alpha.Ready })
	a.mgr.Lock()
	defer a.mgr.Unlock()
	a.input.SetText("")
	a.guestSend(alpha, "#go", "still mine", false, 4)
	if a.input.Text() != "still mine" || !alpha.view("#go").held {
		t.Error("not put back held", a.input.Text(), alpha.view("#go").held)
	}
	alpha.CloseBuffer("#go")
	if !slices.Contains(alpha.Buffers(), "#go") {
		t.Error("removed without a word")
	}
}

// WHOIS answers where it was asked, and a menu made before the chat changed
// does nothing.
func TestRelayWhoisAndNickMenu(t *testing.T) {
	a, h, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	a.mgr.Lock()
	a.submit("/whois ANN")
	a.mgr.Unlock()
	until(t, a, "the answer", func() bool {
		lines := strings.Join(alpha.State.Buffer("#go").Lines, "\n")
		return strings.Contains(lines, "[whois] ann is here") && strings.Contains(lines, "[whois] second")
	})
	a.mgr.Lock()
	labels := func() (out []string) {
		for _, item := range a.guestNickItems(alpha, "#go", "ann", nil) {
			out = append(out, item.label)
		}
		return
	}
	if got := labels(); slices.Contains(got, "Op ann") || !slices.Contains(got, "Whois") {
		t.Error("without operator", got)
	}
	a.mgr.Unlock()
	share := func(target uint64) {
		h.Publish([]webbridge.Network{{ID: 1, Name: "alpha", Buffers: []webbridge.Buffer{
			{ID: 2, Target: target, Name: "#go", OwnNick: "me", Members: []webbridge.Member{{Nick: "ann"}, {Nick: "me", Prefix: "@"}}},
		}}})
	}
	share(4)
	until(t, a, "operator", func() bool { return alpha.State.Roster.Prefix("#go", "me") == "@" })
	a.mgr.Lock()
	items := a.guestNickItems(alpha, "#go", "ann", nil)
	if !slices.Contains(labels(), "Op ann") {
		t.Error("with operator", labels())
	}
	a.mgr.Unlock()
	share(9)
	until(t, a, "the new chat", func() bool { return alpha.GuestBinding("#go") == 9 })
	a.mgr.Lock()
	for _, item := range items {
		if item.label == "Op ann" {
			item.run()
		}
	}
	a.mgr.Unlock()
	select {
	case got := <-h.acts:
		t.Fatal("sent", got)
	case <-time.After(200 * time.Millisecond):
	}
}

// /otr in a relay buffer goes to the host, and a dialog opened for one chat
// does nothing for another under its name.
func TestRelayOTRRefusals(t *testing.T) {
	a, h, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	a.mgr.Lock()
	a.submit("/otr start")
	if a.verifyRelayPeer(alpha, "#go", 99, strings.Repeat("a", 40)) {
		t.Error("verified a chat it wasn't opened for")
	}
	a.mgr.Unlock()
	select {
	case got := <-h.acts:
		t.Fatal("sent from a channel", got)
	case <-time.After(200 * time.Millisecond):
	}
}

// In a private chat /otr start reaches the host, and a script can't take it.
// Needs -tags libotr, as the host offers OTR only then.
func TestRelayOTRStart(t *testing.T) {
	if !otr.Available() {
		t.Skip("built without libotr")
	}
	a, h, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	h.Publish([]webbridge.Network{{ID: 1, Name: "alpha", Buffers: []webbridge.Buffer{
		{ID: 2, Target: 4, Name: "#go", OwnNick: "me"},
		{ID: 6, Target: 7, Name: "ann", Private: true, OwnNick: "me"},
	}}})
	until(t, a, "the chat", func() bool { return alpha.GuestOTR("ann") })
	a.mgr.Lock()
	a.selectBuffer(alpha, "ann")
	a.submit("/otr start")
	a.submit("/otr off")
	a.mgr.Unlock()
	select {
	case got := <-h.acts:
		if got.Kind != "otr" || got.Name != "start" || got.Target != 7 {
			t.Fatalf("%+v", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("not sent")
	}
	select {
	case got := <-h.acts:
		t.Fatal("also sent", got)
	case <-time.After(200 * time.Millisecond):
	}
}

// A network the host drops must not leave an old command under the Enter that
// was meant for a chat.
func TestRelayDroppedNetworkHoldsOldCommand(t *testing.T) {
	a, h, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	// The relay keeps its own row, with its Server buffer, while the window is hidden.
	a.mgr.Lock()
	a.hideRows.irkki = true
	a.mgr.Unlock()
	a.mgr.Lock()
	root := a.netOf(alpha.Parent)
	a.selectBuffer(root, "Server")
	a.input.SetText("/disconnect")
	a.selectBuffer(alpha, "#go")
	a.input.SetText("hello")
	a.mgr.Unlock()
	h.Publish([]webbridge.Network{{ID: 9, Name: "beta", Buffers: []webbridge.Buffer{{ID: 20, Target: 21, Name: "#x", OwnNick: "me"}}}})
	until(t, a, "the drop", func() bool { return a.sel.net == root })
	a.mgr.Lock()
	defer a.mgr.Unlock()
	if a.input.Text() != "/disconnect" || !a.holdRebound() {
		t.Fatal("Enter would run it", a.input.Text())
	}
	if slices.ContainsFunc(root.view("Server").history, func(line string) bool { return strings.Contains(line, "hello") }) {
		t.Fatal("draft in history")
	}
}

// A draft follows its own network, not another the host calls by the same name,
// and never a relay's new address.
func TestRelayDraftStaysWithItsNetwork(t *testing.T) {
	a, h, s := relayApp(t)
	alpha := openChannel(t, a, s.URL)
	network := func(id uint64) webbridge.Network {
		return webbridge.Network{ID: id, Name: "alpha", Buffers: []webbridge.Buffer{{ID: id * 10, Target: id*10 + 1, Name: "#go", OwnNick: "me"}}}
	}
	h.Publish([]webbridge.Network{network(1)})
	a.mgr.Lock()
	a.input.SetText("for the first alpha")
	a.mgr.Unlock()
	h.Publish([]webbridge.Network{network(7)})
	until(t, a, "the replacement", func() bool { return a.mgr.Network(alpha.ID) == nil })
	a.mgr.Lock()
	for _, child := range a.mgr.Children(alpha.Parent) {
		if a.netOf(child).view("#go").draft != "" {
			t.Error("crossed to another network")
		}
	}
	if len(a.kept) != 1 {
		t.Error("not kept", a.kept)
	}
	a.leaveOldHost("home", "http://127.0.0.1:1")
	if len(a.kept) != 0 {
		t.Error("kept for a new address")
	}
	a.mgr.Unlock()
}
