package ui

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	"github.com/rnocx/irkki/internal/relay"
)

func visitWidgets(object fyne.CanvasObject, visit func(fyne.CanvasObject)) {
	seen := map[fyne.CanvasObject]bool{}
	var walk func(fyne.CanvasObject)
	walk = func(o fyne.CanvasObject) {
		if o == nil || seen[o] {
			return
		}
		seen[o] = true
		visit(o)
		if c, ok := o.(*fyne.Container); ok {
			for _, child := range c.Objects {
				walk(child)
			}
		} else if w, ok := o.(fyne.Widget); ok {
			for _, child := range test.WidgetRenderer(w).Objects() {
				walk(child)
			}
		}
	}
	walk(object)
}
func TestConnectionTLSAndBackendSpecificTOTP(t *testing.T) {
	v := featureView(t)
	v.showConnections(false)
	overlay := v.w.Canvas().Overlays().Top()
	var selectBackend *widget.Select
	var form *widget.Form
	var tls *widget.Check
	var testButton *widget.Button
	var tabs *container.AppTabs
	visitWidgets(overlay, func(o fyne.CanvasObject) {
		switch w := o.(type) {
		case *container.AppTabs:
			for _, item := range w.Items {
				if item.Text == "SSH & TLS" {
					tabs = w
				}
			}
		case *widget.Select:
			for _, option := range w.Options {
				if option == "WeeChat Relay" {
					selectBackend = w
				}
			}
		case *widget.Form:
			for _, item := range w.Items {
				if item.Text == "Connection type" {
					form = w
				}
			}
		case *widget.Check:
			if w.Text == "Enable TLS" {
				tls = w
			}
		case *widget.Button:
			if w.Text == "Test tunnel" {
				testButton = w
			}
		}
	})
	if form == nil || selectBackend == nil || tls == nil || !tls.Checked {
		t.Fatal("missing universal TLS / backend selection")
	}
	hasTOTP := func() bool {
		for _, item := range form.Items {
			if item.Text == "Relay TOTP" {
				return true
			}
		}
		return false
	}
	if hasTOTP() {
		t.Fatal("TOTP shown on IRC")
	}
	selectBackend.SetSelected("WeeChat Relay")
	if hasTOTP() {
		t.Fatal("TOTP must be requested at connection time")
	}
	for _, item := range form.Items {
		if item.Text == "Account username" {
			t.Fatal("unused username shown for relay")
		}
	}
	relayPassword := false
	for _, item := range form.Items {
		relayPassword = relayPassword || item.Text == "Relay password"
	}
	if !relayPassword {
		t.Fatal("relay password label missing")
	}
	selectBackend.SetSelected("soju (all networks)")
	if hasTOTP() {
		t.Fatal("TOTP shown on soju")
	}
	accountUsername := false
	for _, item := range form.Items {
		accountUsername = accountUsername || item.Text == "Account username"
	}
	if !accountUsername {
		t.Fatal("soju account username not restored")
	}
	tls.SetChecked(false)
	if tls.Checked {
		t.Fatal("TLS could not be disabled")
	}
	// The SSH pane is not instantiated by Fyne until selected; its form still
	// participates in the custom dialog and is covered by the tunnel tests.
	if tabs == nil {
		t.Fatal("SSH tab missing")
	}
	tabs.SelectIndex(1)
	visitWidgets(overlay, func(o fyne.CanvasObject) {
		if button, ok := o.(*widget.Button); ok && button.Text == "Test tunnel" {
			testButton = button
		}
	})
	if testButton == nil {
		t.Fatal("tunnel test button missing")
	}
}
func TestRelayBuffersMembersLinesAndRenames(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	s := newWorkspace(a)
	defer s.w.Close()
	root := s.networks[0].view
	root.profile = connectionProfile{ID: "relay", Name: "WeeChat", Backend: "weechat"}
	root.ready = true
	root.relayState = &relayState{bindings: map[relay.ID]relayBinding{}, groups: map[string]*view{}, refresh: map[relay.ID]bool{}}
	root.client = &relayCommands{buffers: map[string]relay.Buffer{}}
	snapshot := relay.Buffer{ID: 11, Name: "irc.libera.#go", ShortName: "#go", Title: "Go", LastRead: 0, Local: map[string]string{"plugin": "irc", "server": "libera", "type": "channel", "channel": "#go", "nick": "alex"}, Root: relay.Group{Nicks: []relay.Nick{{ID: 1, Name: "mira", Prefix: "@", Visible: true}}}, Lines: []relay.Line{{ID: 1, Date: "2026-11-09T10:00:00Z", Displayed: true, Prefix: "mira", Message: "relay history", Tags: []string{"nick_mira"}}}}
	root.relayBuffer(snapshot, false)
	if len(s.networks) != 2 || s.active.view != root {
		t.Fatal("relay server group missing or stole focus")
	}
	child := s.networks[1].view
	if !child.roster.Has("#go") || len(child.roster.Members("#go")) != 1 || len(child.history["#go"]) != 1 {
		t.Fatal("relay snapshot missing")
	}
	body := json.RawMessage(`{"id":2,"displayed":true,"date":"2026-11-09T10:01:00Z","prefix":"mira","message":"new line","tags":["nick_mira"]}`)
	root.relayResponse(relay.Response{Type: "line", Event: "buffer_line_added", BufferID: 11, Body: body})
	root.relayResponse(relay.Response{Type: "line", Event: "buffer_line_added", BufferID: 11, Body: body})
	if len(child.history["#go"]) != 2 {
		t.Fatal("relay echo duplicated")
	}
	child.drafts["#go"] = "unsent"
	snapshot.Local["channel"] = "#renamed"
	snapshot.ShortName = "#renamed"
	snapshot.Root = relay.Group{}
	root.relayBuffer(snapshot, false)
	if child.drafts["#renamed"] != "unsent" || len(child.history["#renamed"]) != 2 || len(child.roster.Members("#renamed")) != 0 {
		t.Fatal("buffer rename lost state")
	}
	root.relayResponse(relay.Response{Event: "buffer_closed", BufferID: 11})
	if len(child.history["#renamed"]) != 0 {
		t.Fatal("remote buffer close ignored")
	}
}
func TestTransportSecretsNeverPersist(t *testing.T) {
	p := connectionProfile{ID: "test", SSHHost: "alias", SSHSecret: "private-ssh-secret", RelayTOTP: "123456", DisableTLS: true}
	data, e := json.Marshal(p)
	if e != nil || strings.Contains(string(data), p.SSHSecret) || strings.Contains(string(data), p.RelayTOTP) {
		t.Fatal("secret persisted", e)
	}
	var restored connectionProfile
	json.Unmarshal(data, &restored)
	if !restored.DisableTLS || restored.SSHHost != "alias" {
		t.Fatal("TLS/SSH preference lost")
	}
}

type gatedTyper struct {
	relay.Session
	on bool
}

func (g gatedTyper) Typing(relay.ID, string) error { return nil }
func (g gatedTyper) TypingAvailable() bool         { return g.on }

func TestRelayTypingEventsAndSupport(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	s := newWorkspace(a)
	defer s.w.Close()
	root := s.networks[0].view
	root.profile = connectionProfile{ID: "relay", Name: "WeeChat", Backend: "weechat"}
	root.ready = true
	root.relayState = &relayState{bindings: map[relay.ID]relayBinding{}, groups: map[string]*view{}, refresh: map[relay.ID]bool{}}
	root.client = &relayCommands{buffers: map[string]relay.Buffer{}}
	root.relayBuffer(relay.Buffer{ID: 11, Name: "irc.libera.#go", ShortName: "#go", Local: map[string]string{"plugin": "irc", "server": "libera", "type": "channel", "channel": "#go", "nick": "alex"}}, false)
	child := s.networks[1].view
	typing := func(nick, state string) {
		root.relayResponse(relay.Response{Type: "typing", Event: "typing_set_nick", BufferID: 11, Body: json.RawMessage(`{"nick":"` + nick + `","state":"` + state + `"}`)})
	}
	typing("mira", "active")
	typing("alex", "active") // our own nick is never shown
	if got := child.typingTracker().Who("#go", time.Now()); len(got) != 1 || got[0] != "mira" {
		t.Fatalf("typing nicks %v", got)
	}
	typing("mira", "done")
	if child.typingTracker().Any("#go", time.Now()) {
		t.Fatal("done should clear")
	}
	typing("mira", "paused")
	typing("kai", "active")
	root.relayResponse(relay.Response{Event: "typing_reset_buffer", BufferID: 11})
	if child.typingTracker().Any("#go", time.Now()) {
		t.Fatal("typing_reset_buffer should clear the buffer")
	}
	if (&relayCommands{session: gatedTyper{on: false}}).TypingSupported() || !(&relayCommands{session: gatedTyper{on: true}}).TypingSupported() {
		t.Fatal("typing support must follow the relay version")
	}
}

func TestRelayEchoOfYourOwnMessageReplacesTheLocalLine(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	s := newWorkspace(a)
	defer s.w.Close()
	root := s.networks[0].view
	root.profile = connectionProfile{ID: "relay", Name: "WeeChat", Backend: "weechat"}
	root.ready = true
	root.relayState = &relayState{bindings: map[relay.ID]relayBinding{}, groups: map[string]*view{}, refresh: map[relay.ID]bool{}}
	root.client = &relayCommands{buffers: map[string]relay.Buffer{}}
	root.relayBuffer(relay.Buffer{ID: 11, Name: "irc.libera.#go", ShortName: "#go", LastRead: 0, Local: map[string]string{"plugin": "irc", "server": "libera", "type": "channel", "channel": "#go", "nick": "alex"}}, false)
	child := s.networks[1].view
	child.nick = "alex"
	for _, c := range []struct {
		text, body string
		action     bool
	}{
		{"hello there", `{"id":2,"displayed":true,"date":"2026-11-09T10:01:00Z","prefix":"alex","message":"hello there","tags":["nick_alex"]}`, false},
		{"coloured", `{"id":3,"displayed":true,"date":"2026-11-09T10:02:00Z","prefix":"alex","message":"\u001b[91mcoloured\u001b[0m ","tags":["nick_alex"]}`, false},
		{"waves", `{"id":4,"displayed":true,"date":"2026-11-09T10:03:00Z","prefix":" *","message":"alex waves","tags":["nick_alex"]}`, true},
	} {
		before := len(child.history["#go"])
		child.addPendingChat("#go", []string{c.text}, c.action)
		root.relayResponse(relay.Response{Type: "line", Event: "buffer_line_added", BufferID: 11, Body: json.RawMessage(c.body)})
		if got := len(child.history["#go"]); got != before+1 {
			t.Fatalf("%q shown %d times", c.text, got-before)
		}
	}
	if len(child.pendingEchoes["#go"]) != 0 {
		t.Fatalf("pending left: %v", child.pendingEchoes["#go"])
	}
}
