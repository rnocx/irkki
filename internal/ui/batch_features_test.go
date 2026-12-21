package ui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"fyne.io/fyne/v2/test"
	"github.com/rnocx/irkki/internal/irc"
	"strings"
	"testing"
	"time"
)

func TestBuffersHideReorderCloseAndPersist(t *testing.T) {
	v := featureView(t)
	v.profile = connectionProfile{ID: "test-network", Name: "Test"}
	v.jumpBuffer("Server")
	v.input.setTextAtEnd("server draft")
	v.jumpBuffer("#go")
	v.input.setTextAtEnd("channel draft")
	v.hideBuffer("#go")
	if v.target != "Server" || v.input.Text != "server draft" || v.drafts["#go"] != "channel draft" {
		t.Fatal("hiding leaked or lost a draft")
	}
	for _, ch := range v.visibleBuffers() {
		if ch == "#go" {
			t.Fatal("hidden buffer still visible")
		}
	}
	v.moveBuffer("#design", -1)
	if v.channels[0] != "Server" || v.channels[1] != "#design" {
		t.Fatal("wrong reorder")
	}
	var stored bufferState
	if json.Unmarshal([]byte(v.app.Preferences().String("buffers:test-network")), &stored) != nil || !stored.Hidden["#go"] {
		t.Fatal("order/visibility not saved")
	}
	v.jumpBuffer("#go")
	if v.hidden["#go"] || v.input.Text != "channel draft" {
		t.Fatal("explicit jump did not restore hidden draft")
	}
	v.openQuery("mira")
	v.input.setTextAtEnd("discard this closed draft")
	v.closeBuffer("mira")
	if v.target != "Server" || v.input.Text != "server draft" {
		t.Fatal("closing leaked draft")
	}
	if _, ok := v.drafts["mira"]; ok {
		t.Fatal("closed draft resurrected")
	}
	v.channels = []string{"Server"}
	v.loadBufferState()
	if len(v.channels) != 3 || v.channels[1] != "#design" {
		t.Fatal("saved ordering not restored")
	}
}
func TestIgnoreAndQuietEventsKeepRosterCorrect(t *testing.T) {
	v := featureView(t)
	serverLine(t, v, ":alex!me@h JOIN #go")
	baseline := len(v.history["#go"])
	v.setIgnore("spam*!*@bad.host", false)
	serverLine(t, v, ":spammer!u@bad.host JOIN #go")
	serverLine(t, v, ":spammer!u@bad.host PRIVMSG #go :alex: secret spam")
	if len(v.history["#go"]) != baseline || len(v.mentions) != 0 || v.counts.Unread("#go") != 0 {
		t.Fatal("ignored traffic generated chat activity")
	}
	found := false
	for _, m := range v.roster.Members("#go") {
		if m.Nick == "spammer" {
			found = true
		}
	}
	if !found {
		t.Fatal("ignore broke channel membership")
	}
	v.quietEvents = true
	serverLine(t, v, ":new!u@h JOIN #go")
	if len(v.history["#go"]) != baseline {
		t.Fatal("quiet join was logged")
	}
	serverLine(t, v, ":new!u@h PRIVMSG #go :hello")
	serverLine(t, v, ":new!u@h PART #go :bye")
	if len(v.history["#go"]) != baseline+2 {
		t.Fatal("recent speaker event missing")
	}
	v.setIgnore("spam*!*@bad.host", true)
	if v.ignored("spammer!u@bad.host") {
		t.Fatal("unignore failed")
	}
	if !wildcard("nick[1]", "nick[1]") || wildcard("nick[1]", "nick1") {
		t.Fatal("IRC brackets treated as glob syntax")
	}
}
func TestChannelBrowserFilteringSortingAndBounds(t *testing.T) {
	v := featureView(t)
	v.showChannelBrowser("")
	b := v.browser
	b.loading = true
	b.hideJoined.SetChecked(false)
	b.minUsers.SetText("0")
	for _, s := range []string{":s 321 alex Channel :Users topic", ":s 322 alex #go 42 :Go development", ":s 322 alex #music 150 :Music and audio", ":s 322 alex #design 8 :Design", ":s 323 alex :End"} {
		serverLine(t, v, s)
	}
	if b.loading || len(b.results) != 3 || b.results[0].Name != "#music" {
		t.Fatal("LIST sorting or completion failed")
	}
	b.query.SetText("development")
	if len(b.results) != 1 || b.results[0].Name != "#go" {
		t.Fatal("topic search failed")
	}
	b.query.SetText("")
	b.minUsers.SetText("10")
	if len(b.results) != 2 {
		t.Fatal("minimum users ignored")
	}
	b.sort.SetSelected("Name")
	if b.results[0].Name != "#go" {
		t.Fatal("name sorting failed")
	}
	b.loading = true
	for i := len(b.entries); i < 10000; i++ {
		name := fmt.Sprintf("#c%d", i)
		b.entries[name] = listedChannel{Name: name, Users: 1}
	}
	serverLine(t, v, ":s 322 alex #extra 1 :too many")
	if len(b.entries) != 10000 || !b.truncated {
		t.Fatal("channel list unbounded")
	}
	v.generation++
	m, _ := irc.Parse(":s 322 alex #late 1 :late")
	if v.browserMessage(m) {
		t.Fatal("stale browser consumed new-session results")
	}
}
func TestProfilesExcludePasswordsAndAuthStopsReconnect(t *testing.T) {
	v := featureView(t)
	v.profile = connectionProfile{ID: "profile", Name: "Libera", Address: "irc.libera.chat:6697", Nick: "alex", SASLUser: "account", Reconnect: true}
	v.sessionPassword = "never-save-this"
	v.storeProfile(v.profile)
	saved := v.app.Preferences().String("connections")
	if strings.Contains(saved, "never-save-this") || !strings.Contains(saved, "Libera") {
		t.Fatal("profile serialization leaked secret or lost profile")
	}
	v.input.setTextAtEnd("keep draft")
	v.addLine("#go", chatLine{Author: "mira", Text: "keep history"}, false)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	v.sessionContext = ctx
	v.cancel = cancel
	v.connectionLost(&irc.AuthError{Reason: "rejected"})
	if ctx.Err() == nil || v.retry.Attempts != 0 || v.input.Text != "keep draft" || len(v.history["#go"]) != 1 {
		t.Fatal("auth failure retried or reset state")
	}
	ctx2, cancel2 := context.WithCancel(context.Background())
	v.sessionContext = ctx2
	v.cancel = cancel2
	v.connectionLost(errors.New("network dropped"))
	if v.retry.Attempts != 1 || !strings.Contains(v.status.Text, "reconnect") {
		t.Fatal("transient error did not schedule reconnect")
	}
	v.disconnect()
	if ctx2.Err() == nil {
		t.Fatal("manual disconnect did not cancel reconnect")
	}
	if retryDelay(100) > 32*time.Second || retryDelay(0) != time.Second {
		t.Fatal("retry delay not bounded")
	}
}
func TestSavedProfilesLoadAtStartup(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	data, _ := json.Marshal([]connectionProfile{{ID: "p", Name: "Network", Address: "host:6697", Nick: "nick"}})
	a.Preferences().SetString("connections", string(data))
	v := newView(a)
	defer v.w.Close()
	if len(v.profiles) != 1 || v.profiles[0].Name != "Network" {
		t.Fatal("saved profile missing")
	}
}
