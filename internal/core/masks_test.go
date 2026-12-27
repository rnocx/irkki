package core

import (
	"errors"
	"strings"
	"testing"

	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/relay"
)

func TestMaskReplies(t *testing.T) {
	r := irc.NewRoster()
	for kind, tc := range []struct{ row, end, wee string }{
		{"367", "368", "[1] *!*@bad banned by op on yesterday"},
		{"348", "349", "[2] exception *!*@bad by op on yesterday"},
		{"346", "347", "[3] *!*@bad invited by op on yesterday"},
	} {
		for _, backend := range []string{"direct", "injected", "weechat"} {
			t.Run(backend+tc.row, func(t *testing.T) {
				l := NewMaskList("#go", kind)
				feed := func(cmd, ch string) {
					switch backend {
					case "direct":
						l.Accept(r, irc.Message{Command: cmd, Params: []string{"me", ch, "*!*@bad", "op", "1700000000"}})
					case "injected":
						l.Relay(r, relay.Line{Tags: []string{"irc_" + cmd}, Message: cmd + " " + ch + " *!*@bad op 1700000000"}, true)
					case "weechat":
						l.Relay(r, relay.Line{Tags: []string{"irc_" + cmd}, Message: "[" + ch + "] " + tc.wee}, false)
					}
				}
				feed(tc.row, "#else")
				feed(tc.end, "#else")
				l.Relay(r, relay.Line{Tags: []string{"irc_privmsg"}, Message: tc.row + " #go spam"}, true)
				if !l.Loading || len(l.Rows) != 0 {
					t.Fatal("unrelated line accepted")
				}
				feed(tc.row, "#GO")
				feed(tc.row, "#go")
				feed(tc.end, "#go")
				if l.Loading || len(l.Rows) != 1 || l.Rows[0].Mask != "*!*@bad" || l.Rows[0].Setter != "op" || l.Rows[0].When == "" || len(l.Filter("OP")) != 1 || len(l.Filter("missing")) != 0 {
					t.Fatalf("%+v", l)
				}
			})
		}
	}
}
func TestMaskChanges(t *testing.T) {
	for i, mode := range []string{"b", "e", "I"} {
		l := NewMaskList("#go", i)
		for _, op := range []string{"+", "-"} {
			send, err := l.Request(op, "*!*@example")
			if err != nil {
				t.Fatal(err)
			}
			var calls []string
			if err = send(func(a irc.ToolAction) error { calls = append(calls, a.RelayCommand()); return nil }); err != nil {
				t.Fatal(err)
			}
			if strings.Join(calls, "|") != "/mode #go "+op+mode+" *!*@example|/mode #go +"+mode {
				t.Fatal(calls)
			}
			calls = nil
			err = send(func(a irc.ToolAction) error { calls = append(calls, a.Wire()); return errors.New("offline") })
			if err == nil || len(calls) != 1 {
				t.Fatal("retried failed action")
			}
		}
		for _, bad := range []string{"", "two masks", "a\nJOIN #other", "a,b", ":trailing", strings.Repeat("x", 511)} {
			if _, err := l.Request("+", bad); err == nil {
				t.Fatal("accepted", bad)
			}
		}
		l.Accept(irc.NewRoster(), irc.Message{Command: "482", Params: []string{"me", "#go", "operator required"}})
		if l.Loading || !strings.Contains(l.Error, "operator") {
			t.Fatal(l)
		}
	}
}
