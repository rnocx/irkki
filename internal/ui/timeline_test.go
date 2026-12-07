package ui

import (
	"image/png"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"github.com/rnocx/irkki/internal/irc"
)

func historyMessage(t *testing.T, line string) irc.Message {
	t.Helper()
	m, e := irc.Parse(line)
	if e != nil {
		t.Fatal(e)
	}
	return m
}
func TestHistoryMergeOrderingDedupAndStateIsolation(t *testing.T) {
	v := featureView(t)
	v.nick = "alex"
	v.ensureBuffer("#history", false)
	v.initTimeline()
	read := time.Date(2026, 11, 9, 10, 0, 0, 0, time.UTC)
	v.timeline.readTimes[v.roster.Fold("#history")] = read
	serverLine(t, v, "@time=2026-11-09T10:03:00.000Z;msgid=live :mira PRIVMSG #history :new live")
	batch := &irc.HistoryBatch{Target: "#history", Kind: "chathistory", Messages: []irc.Message{
		historyMessage(t, "@time=2026-11-09T10:02:00.000Z;msgid=b :mira PRIVMSG #history :alex: missed"),
		historyMessage(t, "@time=2026-11-09T09:59:00.000Z;msgid=a :mira PRIVMSG #history :already read"),
		historyMessage(t, "@time=2026-11-09T10:03:00.000Z;msgid=live :mira PRIVMSG #history :new live"),
		historyMessage(t, ":ghost JOIN #wrong"),
	}}
	target := v.target
	v.receiveHistory(batch)
	lines := v.history["#history"]
	if len(lines) != 3 || lines[0].MessageID != "a" || lines[1].MessageID != "b" || lines[2].MessageID != "live" {
		t.Fatal(lines)
	}
	if v.target != target || v.roster.Has("#wrong") || v.counts.Unread("#history") != 2 || v.counts.Highlights("#history") != 1 {
		t.Fatal("history changed live roster/focus or unread accounting", v.counts)
	}
	v.receiveHistory(batch)
	if len(v.history["#history"]) != 3 || v.counts.Unread("#history") != 2 {
		t.Fatal("replayed batch duplicated history")
	}
	serverLine(t, v, ":s MARKREAD #history timestamp=2026-11-09T10:02:00.000Z")
	if v.counts.Unread("#history") != 1 || v.counts.Highlights("#history") != 0 {
		t.Fatal("marker did not clear only older unread lines", v.counts)
	}
	serverLine(t, v, ":s MARKREAD #history timestamp=2026-11-09T09:00:00.000Z")
	if v.counts.Unread("#history") != 1 {
		t.Fatal("read marker moved backwards")
	}
	if v.app.Preferences().String("readMarkers."+v.profile.ID) != "" && v.profile.ID == "" {
		t.Fatal("unsaved profile marker persisted")
	}
}
func TestOlderHistoryDoesNotBecomeNewActivity(t *testing.T) {
	v := featureView(t)
	v.initTimeline()
	v.ensureBuffer("#old", false)
	v.timeline.readTimes[v.roster.Fold("#old")] = time.Date(2026, 11, 9, 1, 0, 0, 0, time.UTC)
	v.timeline.pending[v.roster.Fold("#old")] = historyRequest{before: true}
	v.receiveHistory(&irc.HistoryBatch{Target: "#old", Kind: "chathistory", Exhausted: true, Messages: []irc.Message{historyMessage(t, "@time=2026-11-09T02:00:00.000Z :mira PRIVMSG #old :alex: older page")}})
	if v.counts.Unread("#old") != 0 || !v.timeline.exhausted[v.roster.Fold("#old")] {
		t.Fatal("manual backfill counted as new")
	}
	count := len(v.history["#old"])
	serverLine(t, v, "@time=2026-11-09T03:00:00.000Z :alex PRIVMSG #old :sent on another device")
	if len(v.history["#old"]) != count+1 || v.counts.Unread("#old") != 0 {
		t.Fatal("self echo duplicated or counted unread")
	}
}
func TestReadMarkersStaySeparateAcrossNetworks(t *testing.T) {
	_, one, two := unifiedFixture(t)
	serverLine(t, one, ":s MARKREAD #same timestamp=2026-11-09T10:00:00.000Z")
	if !two.timeline.readTimes[two.roster.Fold("#same")].IsZero() {
		t.Fatal("read marker crossed network")
	}
	if one.app.Preferences().String("readMarkers.libera") == "" {
		t.Fatal("marker not persisted per profile")
	}
}
func TestZNCNetworkParsingAndControlTraffic(t *testing.T) {
	rows := []string{"+---+", "| Network | On IRC | IRC Server | IRC User | Channels |", "| libera | Yes | irc.libera.chat | nick | 3 |", "| oftc | No | - | nick | 0 |", "| libera | Yes | server | nick | 3 |"}
	networks := parseZNCNetworks(rows)
	if len(networks) != 2 || networks[0].name != "libera" || networks[1].state != "disconnected" {
		t.Fatal(networks)
	}
	if zncLogin("alex", "oftc") != "alex/oftc" || zncLogin("alex@laptop", "") != "alex@laptop-control" {
		t.Fatal("ZNC client names corrupted")
	}
	v := featureView(t)
	v.profile.Bouncer = "znc"
	v.bouncerControl = true
	v.discovery = &networkDiscovery{token: "done", networks: map[string]discoveredNetwork{}}
	for _, row := range rows {
		serverLine(t, v, ":*status!status@znc.in PRIVMSG alex :"+row)
	}
	serverLine(t, v, ":s PONG s :done")
	if len(v.discovery.networks) != 2 {
		t.Fatal("ZNC discovery reply lost")
	}
	serverLine(t, v, ":alex JOIN #duplicate")
	serverLine(t, v, ":friend PRIVMSG #duplicate :control connection copy")
	if v.roster.Has("#duplicate") || len(v.history["#duplicate"]) != 0 {
		t.Fatal("control connection duplicated upstream chat")
	}
}
func TestFormattingParsingAndRendering(t *testing.T) {
	raw := "normal \x02bold\x02 \x1ditalic\x1d \x1funderline\x1f \x0304,02red on blue\x0f \x04ff8800hex\x0f \x1b[38;2;120;180;220mRGB\x1b[0m https://example.com/image.png"
	if got := plainIRC(raw); strings.ContainsAny(got, "\x02\x03\x04\x1b") || !strings.Contains(got, "red on blue") || !strings.Contains(got, "RGB") {
		t.Fatal(got)
	}
	spans := parseIRC(raw)
	bold, bg, rgb := false, false, false
	for _, span := range spans {
		bold = bold || span.style.bold
		bg = bg || span.style.bg != ""
		rgb = rgb || span.style.fg == "#78b4dc"
	}
	if !bold || !bg || !rgb {
		t.Fatal(spans)
	}
	a := test.NewApp()
	defer a.Quit()
	v := newView(a)
	defer v.w.Close()
	v.w.Show()
	v.addLine("Server", chatLine{Text: raw}, false)
	v.w.Resize(fyne.NewSize(1000, 600))
	v.topics["#formatted"] = "\x02Bold topic\x02 and \x0304colored\x0f"
	v.ensureBuffer("#formatted", true)
	v.addLine("#formatted", chatLine{Author: "mira", Text: raw}, false)
	if path := os.Getenv("IRKKI_RENDER_PATH"); path != "" {
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err = png.Encode(f, v.w.Canvas().Capture()); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	if v.w.Canvas().Capture().Bounds().Dx() == 0 {
		t.Fatal("empty formatting capture")
	}
	words := newFormattedText(raw).words
	linked := false
	for _, word := range words {
		linked = linked || word.link != nil
	}
	if !linked {
		t.Fatal("formatted links not clickable")
	}
	if len(previewLinks(raw)) != 1 || !isImageURL("https://example.com/image.png?query=1") {
		t.Fatal("preview discovery lost formatted URL")
	}
}

func TestBouncerDiscoveryCreatesIndependentChildrenWithoutFocusStealing(t *testing.T) {
	s, parent, other := unifiedFixture(t)
	parent.profile.Bouncer = "soju"
	parent.profile.DisableTLS = true
	parent.profile.SSHHost = "my-ssh-alias"
	parent.sessionPassword = "memory-secret"
	parent.bouncerControl = true
	starts := 0
	s.startDiscovered = func(child *view, p connectionProfile, password string) {
		starts++
		if !p.DisableTLS || p.SSHHost != "my-ssh-alias" {
			t.Fatal("bouncer child lost transport settings")
		}
		if password != "memory-secret" {
			t.Fatal("child lost parent credentials")
		}
		child.profile = p
		child.ready = true
	}
	active := s.active
	serverLine(t, parent, ":soju BOUNCER NETWORK 42 name=Libera\\sChat;state=connected")
	if len(s.networks) != 3 || s.active != active || s.active.view != other || starts != 1 {
		t.Fatal("discovery stole focus or duplicated child")
	}
	child := s.networks[2].view
	if child.profile.NetworkID != "42" || child.profile.ParentID != parent.profile.ID || child.profile.Name != "Libera / Libera Chat" {
		t.Fatal(child.profile)
	}
	serverLine(t, parent, ":soju BOUNCER NETWORK 42 state=disconnected")
	if starts != 1 || len(s.networks) != 3 || child.upstreamState != "disconnected" {
		t.Fatal("partial update replaced network")
	}
	serverLine(t, parent, ":soju BOUNCER NETWORK 42 *")
	if len(s.networks) != 2 || s.active != active {
		t.Fatal("deleted network retained or focus changed")
	}
}

func TestHistoryErrorDoesNotCancelOtherBuffers(t *testing.T) {
	v := featureView(t)
	v.initTimeline()
	v.timeline.pending["#a"] = historyRequest{before: true}
	v.timeline.pending["#b"] = historyRequest{before: true}
	serverLine(t, v, ":s FAIL CHATHISTORY INVALID_TARGET BEFORE #a :denied")
	if _, ok := v.timeline.pending["#a"]; ok {
		t.Fatal("failed history request retained")
	}
	if _, ok := v.timeline.pending["#b"]; !ok {
		t.Fatal("unrelated history request cancelled")
	}
}
func TestFormattingControlEdges(t *testing.T) {
	for _, code := range []string{"i0", "i15", "i16", "i98", "i99", "a0", "a255", "#aabbcc"} {
		if formatColor(code, foreground) == nil {
			t.Fatal(code)
		}
	}
	if got := plainIRC("left\x1b]0;not-a-terminal-command\x07right"); got != "leftright" {
		t.Fatal(got)
	}
	if got := plainIRC("a\x03,b\x0304,c"); got != "a,b,c" {
		t.Fatal(got)
	}
}

func TestSojuDiscoveryDoesNotSendNoticesToCurrentChannel(t *testing.T) {
	s, parent, child := unifiedFixture(t)
	parent.profile.Bouncer = "soju"
	parent.bouncerControl = true
	child.profile.ParentID = parent.profile.ID
	child.profile.Bouncer = "soju"
	child.profile.NetworkID = "42"
	child.profile.ID = childProfileID(parent.profile, "42")
	child.ensureBuffer("#origin", true)
	child.refreshNetworks()
	child.ensureBuffer("#current", true)

	serverLine(t, parent, ":soju NOTICE alex :alice joined #elsewhere")
	serverLine(t, parent, ":soju BOUNCER NETWORK 42 name=Libera;state=connected")

	if lines := child.history["#current"]; len(lines) != 0 {
		t.Fatalf("traffic leaked into the current channel: %v", lines)
	}
	if lines := parent.history["Server"]; !slices.ContainsFunc(lines, func(line chatLine) bool {
		return strings.Contains(line.Text, "alice joined #elsewhere")
	}) {
		t.Fatalf("missing notice in Server activity: %v", lines)
	}
	if lines := child.history["#origin"]; !slices.ContainsFunc(lines, func(line chatLine) bool {
		return strings.Contains(line.Text, "Bouncer network: Libera")
	}) {
		t.Fatalf("missing discovery reply in originating buffer: %v", lines)
	}
	if s.active.view != child || child.target != "#current" {
		t.Fatal("discovery changed the active channel")
	}
}

func TestSojuJoinsStayInTheirNetworkAndChannel(t *testing.T) {
	s, first, second := unifiedFixture(t)
	first.profile.Bouncer, first.profile.NetworkID = "soju", "1"
	second.profile.Bouncer, second.profile.NetworkID = "soju", "2"
	first.quietEvents, second.quietEvents = false, false
	second.ensureBuffer("#other", false)

	serverLine(t, first, ":alice!u@h JOIN #same")
	serverLine(t, second, ":bob!u@h JOIN #other")
	serverLine(t, second, ":alex!u@h JOIN #new")

	if lines := second.history["#same"]; len(lines) != 0 {
		t.Fatalf("joins leaked into the active transcript: %v", lines)
	}
	for _, want := range []struct {
		view    *view
		channel string
		text    string
	}{
		{first, "#same", "alice joined"},
		{second, "#other", "bob joined"},
		{second, "#new", "alex joined"},
	} {
		if lines := want.view.history[want.channel]; len(lines) != 1 || lines[0].Text != want.text {
			t.Errorf("history for %s on %s: %v", want.channel, want.view.profile.Name, lines)
		}
	}
	if s.active.view != second || second.target != "#same" {
		t.Fatal("joining another channel changed the active view")
	}
}
