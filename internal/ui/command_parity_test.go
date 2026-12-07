package ui

import (
	"fmt"
	"strings"
	"testing"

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
	sent []string
}

func (r *inputRecorder) Input(id relay.ID, text string) error {
	r.sent = append(r.sent, fmt.Sprint(id)+"|"+text)
	return nil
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
