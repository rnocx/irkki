package ui

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"
	"github.com/rnocx/irkki/internal/command"
	"github.com/rnocx/irkki/internal/relay"
)

// Commands handled before parseCommand in view.send, or by irc.ParseTool.
var guiPreParsed = map[string]bool{
	"/settings": true, "/userinfo": true, "/keybinds": true,
	"/op": true, "/deop": true, "/voice": true, "/devoice": true,
	"/kick": true, "/ban": true, "/unban": true, "/ctcp": true,
}

func TestEveryRegisteredGUICommandIsRecognized(t *testing.T) {
	for _, spec := range command.For(false) {
		if guiPreParsed[spec.Name] {
			continue
		}
		_, err := parseCommand(spec.Name, "#chan")
		if err != nil && strings.Contains(err.Error(), "Unknown command") {
			t.Errorf("%s is registered for the GUI but parseCommand does not know it", spec.Name)
		}
	}
}

func TestUnregisteredGUICommandIsUnknown(t *testing.T) {
	// A command the GUI does not offer must not silently parse.
	for _, spec := range command.Registry {
		if spec.Where&command.GUI != 0 || guiPreParsed[spec.Name] {
			continue
		}
		if _, err := parseCommand(spec.Name, "#chan"); err == nil {
			t.Errorf("%s is not registered for the GUI yet parses", spec.Name)
		}
	}
}

// /move inserts at the position (as in the terminal frontend) rather than
// swapping two buffers, and never displaces the pinned Server buffer.
func TestMoveBufferInsertsAndKeepsServerFirst(t *testing.T) {
	v := featureView(t)
	v.channels = []string{"Server", "#a", "#b", "#c"}
	v.moveBuffer("#c", -2)
	if got := strings.Join(v.channels, " "); got != "Server #c #a #b" {
		t.Fatalf("insert: %s", got)
	}
	v.moveBuffer("#c", -9)
	if got := strings.Join(v.channels, " "); got != "Server #c #a #b" {
		t.Fatalf("server displaced: %s", got)
	}
	v.moveBuffer("Server", 2)
	if v.channels[0] != "Server" {
		t.Fatalf("server moved: %v", v.channels)
	}
}

func TestJoinCommandCarriesAChannelKey(t *testing.T) {
	c, err := parseCommand("/join #secret hunter2", "Server")
	if err != nil || c.Target != "#secret" || c.Text != "hunter2" {
		t.Fatalf("got %+v, %v", c, err)
	}
	c, err = parseCommand("/join #open", "Server")
	if err != nil || c.Target != "#open" || c.Text != "" {
		t.Fatalf("got %+v, %v", c, err)
	}
	for _, bad := range []string{"/join", "/join #a b c", "/join nochannel"} {
		if _, err := parseCommand(bad, "Server"); err == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
}

type inputRecorder struct {
	relay.Session
	mu   sync.Mutex
	sent []string
}

func (r *inputRecorder) Input(id relay.ID, text string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sent = append(r.sent, fmt.Sprint(id)+"|"+text)
	return nil
}

func (r *inputRecorder) snapshot() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.sent...)
}

func TestRelayJoinSendsTheKey(t *testing.T) {
	rec := &inputRecorder{}
	c := &relayCommands{session: rec, buffers: map[string]relay.Buffer{"Server": {ID: 1}}}
	if err := c.JoinKey("#secret", "hunter2"); err != nil {
		t.Fatal(err)
	}
	if err := c.JoinKey("#open", ""); err != nil {
		t.Fatal(err)
	}
	if err := c.JoinKey("#x", "bad key"); err == nil {
		t.Error("a key with a space must be refused")
	}
	if len(rec.sent) != 2 || rec.sent[0] != "1|/join #secret hunter2" || rec.sent[1] != "1|/join #open" {
		t.Errorf("sent %v", rec.sent)
	}
}

// WeeChat answers /help itself; "/help irkki" is how to reach Irkki's list.
func TestWeeChatHelpIsSentToWeeChat(t *testing.T) {
	a := test.NewApp()
	s := newWorkspace(a)
	s.w.Show()
	t.Cleanup(func() { s.w.Close(); a.Quit() })
	v := s.networks[0].view
	rec := &inputRecorder{}
	v.profile = connectionProfile{ID: "n", Name: "WeeChat", Backend: "weechat"}
	v.nick = "me"
	v.ready = true
	v.client = &relayCommands{session: rec, buffers: map[string]relay.Buffer{"Server": {ID: 1}}}
	v.target = "Server"
	v.sendNow("/help otr")
	deadline := time.Now().Add(2 * time.Second)
	for len(rec.snapshot()) == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := rec.snapshot(); len(got) != 1 || got[0] != "1|/help otr" {
		t.Fatalf("sent %v, want /help otr to WeeChat", got)
	}
	v.sendNow("/help irkki join")
	time.Sleep(100 * time.Millisecond)
	if got := rec.snapshot(); len(got) != 1 {
		t.Fatalf("/help irkki must stay local, sent %v", got)
	}
}

type otrSession struct{ relay.Session }

func (otrSession) OTRRequire(relay.ID) {}
func (otrSession) OTRControl(id relay.ID, op, fp string) ([]string, error) {
	return []string{fmt.Sprint(id) + ":" + op}, nil
}

// Only sessions that encrypt for themselves offer /otr to scripts; WeeChat
// has its own plugin and gets nothing here.
func TestRelayOTRIsOfferedOnlyWhereTheSessionHasIt(t *testing.T) {
	if (&relayCommands{session: &inputRecorder{}, buffers: map[string]relay.Buffer{}}).otr() != nil {
		t.Error("a session without OTR must not offer it")
	}
	c := &relayCommands{session: otrSession{}, buffers: map[string]relay.Buffer{"Libera / bob": {ID: 4}}}
	session := c.otr()
	if session == nil {
		t.Fatal("an Injected-style session must offer OTR")
	}
	notices, err := session.OTRControl("bob", "status", "")
	if err != nil || len(notices) != 1 || notices[0] != "4:status" {
		t.Errorf("got %v, %v", notices, err)
	}
	if _, err := session.OTRControl("carol", "status", ""); err == nil {
		t.Error("an unopened conversation must be refused")
	}
}

func TestRelayOTRRefusesAnAmbiguousName(t *testing.T) {
	c := &relayCommands{session: otrSession{}, buffers: map[string]relay.Buffer{"Libera / bob": {ID: 1}, "OFTC / bob": {ID: 2}}}
	if _, err := c.otr().OTRControl("bob", "off", ""); err == nil {
		t.Error("a nickname on two networks must not be guessed")
	}
	if _, err := c.otr().OTRControl("OFTC / bob", "off", ""); err != nil {
		t.Errorf("the full buffer name must work: %v", err)
	}
}

// An Injected connection's per-network view is labelled weechat internally.
// /otr and /help must follow the connection's real backend.
func TestInjectedChildViewUsesTheOwnersBackend(t *testing.T) {
	a := test.NewApp()
	s := newWorkspace(a)
	s.w.Show()
	t.Cleanup(func() { s.w.Close(); a.Quit() })
	owner := s.networks[0].view
	owner.profile = connectionProfile{ID: "root", Name: "Inj", Backend: "injected-api"}
	child := makeView(owner.app, owner.w)
	child.relayOwner = owner
	child.profile = connectionProfile{ID: "root/relay/irc:net", ParentID: "root", Name: "Inj / net", Backend: "weechat"}
	if got := child.backendKind(); got != "injected-api" {
		t.Fatalf("child backend = %q", got)
	}
}

// Opening a private conversation from the window reaches the relay, so Injected
// and WeeChat have a buffer for OTR. A direct connection has nothing to tell.
func TestOpeningAQueryAsksTheRelayToOpenIt(t *testing.T) {
	for backend, want := range map[string]bool{"injected-api": true, "weechat": true, "irc": false} {
		a := test.NewApp()
		s := newWorkspace(a)
		s.w.Show()
		v := s.networks[0].view
		rec := &inputRecorder{}
		v.profile = connectionProfile{ID: "n", Name: "n", Backend: backend}
		v.nick = "me"
		v.ready = true
		v.client = &relayCommands{session: rec, buffers: map[string]relay.Buffer{"Server": {ID: 1}}}
		v.openRemoteQuery("bob")
		v.openRemoteQuery("#chan")
		deadline := time.Now().Add(time.Second)
		for want && len(rec.snapshot()) == 0 && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
		}
		time.Sleep(50 * time.Millisecond)
		got := rec.snapshot()
		if want && (len(got) != 1 || got[0] != "1|/query bob") {
			t.Errorf("%s sent %v, want /query bob once", backend, got)
		}
		if !want && len(got) != 0 {
			t.Errorf("%s sent %v, want nothing", backend, got)
		}
		s.w.Close()
		a.Quit()
	}
}
