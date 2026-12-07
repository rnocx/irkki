package ui

import (
	"fyne.io/fyne/v2/test"
	"strings"
	"testing"
	"time"
)

func TestIRCv3ServerMetadataAndNicklist(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	v := newView(a)
	defer v.w.Close()
	v.nick = "me"
	v.ready = true
	for _, line := range []string{":s 005 me PREFIX=(ov)@+ :supported", ":me!u@h JOIN #go * :Me", ":alice!a@host JOIN #go alice-account :Alice Smith", ":s 353 me = #go :@+alice me", ":s 366 me #go :end"} {
		serverLine(t, v, line)
	}
	v.jumpBuffer("#go")
	serverLine(t, v, "@time=2026-11-09T08:12:34.567Z;account=alice-account;msgid=one :alice!a@host PRIVMSG #go :hello")
	line := v.history["#go"][len(v.history["#go"])-1]
	if line.At.UTC().Format(time.RFC3339Nano) != "2026-11-09T08:12:34.567Z" || line.Account != "alice-account" || line.MessageID != "one" {
		t.Fatal(line)
	}
	count := len(v.history["#go"])
	serverLine(t, v, "@time=2026-11-09T08:12:34.567Z;msgid=one :alice!a@host PRIVMSG #go :hello")
	if len(v.history["#go"]) != count {
		t.Fatal("duplicate msgid repeated chat")
	}
	serverCount := len(v.history["Server"])
	serverLine(t, v, "@+typing=active :alice!a@host TAGMSG #go")
	if len(v.history["#go"]) != count || len(v.history["Server"]) != serverCount {
		t.Fatal("tag-only traffic displayed")
	}
	serverLine(t, v, ":alice!a@host AWAY :Lunch")
	tag := v.nickTag("", "")
	found := false
	for i, row := range v.nickRows {
		if row.Member.Nick == "alice" {
			v.updateNickRow(i, tag)
			found = true
		}
	}
	if !found || tag.prefix != "@" || !strings.Contains(tag.label, "(away)") {
		t.Fatal(tag.label, tag.prefix)
	}
	info := v.userInfoText("alice")
	if !strings.Contains(info, "alice-account") || !strings.Contains(info, "Alice Smith") || !strings.Contains(info, "Lunch") {
		t.Fatal(info)
	}
	serverLine(t, v, ":alice!a@host ACCOUNT *")
	serverLine(t, v, ":alice!a@host AWAY")
	if strings.Contains(v.userInfoText("alice"), "Away:") || !strings.Contains(v.userInfoText("alice"), "Not logged in") {
		t.Fatal(v.userInfoText("alice"))
	}
	// Unknown and malformed time tags retain the message with receive-time fallback.
	before := time.Now()
	serverLine(t, v, "@time=bad;future/example=value :alice PRIVMSG #go :still works")
	if last := v.history["#go"][len(v.history["#go"])-1]; last.At.Before(before) || last.Text != "still works" {
		t.Fatal(last)
	}
}
