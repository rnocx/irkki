package tui

import (
	"slices"
	"strings"
	"time"

	"github.com/rivo/tview"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relayapi"
)

// The Irkki window is a local buffer for output about the program itself, such
// as /relay list. Its network is kept out of a.networks, so scripts and search
// never see it. A relay host shares it with guests allowed to run commands.
const (
	consoleName     = "Irkki"
	globalConsoleID = "__irkki_console__"
	consoleLines    = 1000
)

func isConsole(s selection) bool { return s.n != nil && s.n.profile.ID == globalConsoleID }

func (a *app) consoleSelection() selection { return selection{a.consoleNet, consoleName} }

func (a *app) consoleShown() bool { return !a.visual.HideIrkki }

func (a *app) consoleUnread() int {
	unread := a.consoleNet.state.Buffer(consoleName).Unread
	if a.merged() {
		for _, n := range a.networks {
			if name := n.hostWindowName(); name != "" {
				unread += n.state.Buffer(name).Unread
			}
		}
	}
	return unread
}

// consoleAdd appends lines to the window and marks it unread. The caller
// renders. A relay host shares them with guests it allows to run commands.
func (a *app) consoleAdd(lines ...string) { a.consoleWrite(true, lines) }

// consoleWrite is consoleAdd. What another host told this computer is not
// shared onward.
func (a *app) consoleWrite(share bool, lines []string) {
	if !a.consoleShown() {
		return
	}
	b := a.consoleNet.state.Buffer(consoleName)
	for _, line := range lines {
		b.Add(core.Entry{Text: clean(line), At: time.Now(), Unread: true, Live: true, Upstream: share})
	}
	if drop := len(b.Entries) - consoleLines; drop > 0 {
		b.Entries = slices.Delete(b.Entries, 0, drop)
		a.chatCache = nil
	}
}

// report answers a command: in the status bar, and in the window to read later.
func (a *app) report(text string) {
	a.consoleAdd(text)
	a.render()
	a.message(text)
	if a.settingsChanged != nil {
		a.settingsChanged(text)
	}
}

// reportBlock is report for output with several rows. The status bar names it
// instead of repeating it, unless the window is hidden.
func (a *app) reportBlock(title string, rows []string, fallback string) {
	a.showBlock(true, title, rows, fallback)
}

func (a *app) showBlock(share bool, title string, rows []string, fallback string) {
	if !a.consoleShown() {
		a.message(fallback)
		return
	}
	a.consoleWrite(share, append([]string{title}, rows...))
	a.render()
	if a.selected != a.consoleSelection() {
		a.message(title + " · in the Irkki window")
	}
}

// commandEcho records which command the following output answers. Only parts
// known to hold no secret are repeated, so a password typed by mistake is not
// kept on screen.
func commandEcho(cmd string, args []string) string {
	if len(args) == 0 {
		return "> " + cmd
	}
	// Only the verb: what follows names servers and accounts.
	if cmd == "/server" {
		if verb := strings.ToLower(args[0]); verb == "list" || slices.Contains(relayapi.ServerVerbs, verb) {
			return "> /server " + verb
		}
		return "> /server …"
	}
	verbs := map[string][]string{
		"/relay":  {"add", "networks", "password", "start", "restart", "stop", "list", "status", "clients", "logins", "autostart", "disconnect", "remove", "help"},
		"/web":    {"start", "stop", "status", "sessions", "history", "revoke", "password", "help"},
		"/remote": {"add", "connect", "reconnect", "disconnect", "remove", "status", "list", "autoconnect", "run"},
	}
	verb := strings.ToLower(args[0])
	if !slices.Contains(verbs[cmd], verb) {
		return "> " + cmd + " …"
	}
	shown, rest := []string{"> " + cmd, verb}, args[1:]
	complete := len(rest) == 0
	switch {
	case cmd == "/relay" && verb == "add":
		if relayArgsValid(rest) {
			shown, complete = append(shown, rest...), true
			// Certificate and key paths stay out of the window guests see.
			if rest[0] == "tls.api" {
				shown, complete = append(shown[:2], rest[0], rest[1]), false
			}
		}
	case cmd == "/relay" && verb == "disconnect" && len(rest) == 1 && strings.Trim(rest[0], "0123456789") == "":
		shown, complete = append(shown, rest[0]), true
	case cmd == "/relay" && verb == "autostart" && len(rest) == 1 && (rest[0] == "on" || rest[0] == "off"):
		shown, complete = append(shown, rest[0]), true
	case cmd == "/remote" && verb == "run":
		if len(rest) > 1 && remoteAlias.MatchString(rest[0]) {
			// The answer names the network, so what was typed isn't repeated.
			if request, target, ok := hostRequest(rest[1:]); ok {
				shown, complete = append(shown, rest[0], request), target == ""
			}
		}
	case cmd == "/remote" && len(rest) > 0 && remoteAlias.MatchString(rest[0]):
		shown = append(shown, rest[0])
		tail := rest[1:]
		complete = len(tail) == 0
		if verb == "add" && len(tail) > 0 {
			plain := len(tail) == 2 && tail[1] == "-allow-plain"
			if u, err := relayapi.Endpoint(tail[0], plain); err == nil && (len(tail) == 1 || plain) {
				shown, complete = append(shown, u.String()), true
				if plain {
					shown = append(shown, "-allow-plain")
				}
			}
		}
		if verb == "autoconnect" && len(tail) == 1 && (tail[0] == "on" || tail[0] == "off") {
			shown, complete = append(shown, tail[0]), true
		}
	}
	if !complete {
		shown = append(shown, "…")
	}
	return strings.Join(shown, " ")
}

// noteRemotes records when a relay host connects, drops or gives a new reason
// for staying down.
func (a *app) noteRemotes() {
	for _, n := range a.networks {
		if n.profile.Backend != "irkki" {
			continue
		}
		line := ""
		switch {
		case n.status == "connected":
			line = "connected"
		case n.connectionError != "":
			line = clean(n.connectionError)
		case n.noted == "connected":
			line = "disconnected"
		}
		if line != "" && line != n.noted {
			n.noted = line
			a.consoleAdd("[" + n.profile.Name + "] " + line)
		}
	}
}

func (a *app) renderConsole() {
	b := a.consoleTranscript()
	v := a.view(a.selected)
	audience := "this computer only"
	if a.windowShared() {
		audience = "shared with relay guests"
	}
	title := consoleName
	if a.merged() {
		title += " · typing to this computer"
		if n := a.inputTarget(); n != nil {
			title = consoleName + " · typing to " + clean(n.profile.Name)
		}
	}
	a.chat.SetTitle(" " + tview.Escape(title) + " · " + audience + " ")
	if a.rendered == a.selected {
		v.Row, v.Column = a.chat.GetScrollOffset()
	}
	transcript := a.transcriptText(b, v)
	if len(b.Entries) == 0 {
		transcript = tview.Escape("Output from /relay, /web and /remote is kept here until you quit.")
	}
	if a.chatSelection == nil {
		if a.chat.GetText(false) != transcript {
			a.chat.SetText(transcript)
		}
		if v.Hold {
			a.chat.ScrollTo(v.Row, v.Column)
		} else {
			a.chat.ScrollToEnd()
		}
	}
	a.nicks.SetText("")
	a.rendered = a.selected
}

// consoleRefuses reports whether a line would send something from the window,
// which has nowhere to send it.
func consoleRefuses(text string) bool {
	if !strings.HasPrefix(text, "/") || strings.HasPrefix(text, "//") {
		return true
	}
	name, _, _ := strings.Cut(text, " ")
	return slices.Contains([]string{"/me", "/part", "/topic", "/move", "/history", "/paste", "/upload", "/share", "/disconnect", "/query", "/msg"}, strings.ToLower(name))
}

const consoleChat = "Nothing is sent from this window · type a /command or pick a channel"
