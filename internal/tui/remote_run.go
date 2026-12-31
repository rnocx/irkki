package tui

import (
	"slices"
	"strings"
	"time"

	"github.com/rnocx/irkki/internal/relayapi"
)

type hostClient interface {
	Host(string) (relayapi.HostReply, error)
}

// remoteRun handles /remote run NAME REPORT. It uses the open session, so it
// needs no saved password.
func (a *app) remoteRun(args []string) {
	if len(args) != 2 || !remoteAlias.MatchString(args[0]) || !slices.Contains(relayapi.HostReports, strings.ToLower(args[1])) {
		a.report("/remote run NAME " + strings.Join(relayapi.HostReports, "|"))
		return
	}
	name, report := strings.ToLower(args[0]), strings.ToLower(args[1])
	var n *network
	for _, other := range a.networks {
		if other.profile.Backend == "irkki" && other.profile.ID == "remote:"+name {
			n = other
		}
	}
	if n == nil {
		a.report(name + " is not connected · /remote connect " + name)
		return
	}
	a.askHost(n, report, func(title string, rows []string, err string) {
		if err != "" {
			a.report(err)
			return
		}
		a.showBlock(false, title, rows, title+" · "+strings.Join(rows, " · "))
	})
}

// askHost fetches one report and hands it to show on the UI loop, or the
// reason there is none.
func (a *app) askHost(n *network, report string, show func(title string, rows []string, err string)) {
	name := n.profile.Name
	client, ok := n.relay.(hostClient)
	if !ok || n.status != "connected" {
		show("", nil, name+" is not connected · /remote connect "+name)
		return
	}
	if n.hostBusy {
		show("", nil, "Still waiting for "+name)
		return
	}
	n.hostBusy = true
	generation := n.generation
	go func() {
		reply, err := client.Host(report)
		a.post(func() {
			n.hostBusy = false
			switch {
			case n.generation != generation:
				show("", nil, name+" reconnected before it answered · ask again")
			case err != nil:
				show("", nil, name+": "+clean(err.Error()))
			default:
				show(name+" · "+clean(reply.Title), hostRows(reply), "")
			}
		})
	}()
}

// isHostWindow reports whether a buffer is the relay host's Irkki window. It
// stays one while the connection is down, so that /relay typed there never
// falls through to this computer.
func (n *network) isHostWindow(name string) bool {
	if n == nil || n.profile.Backend != "irkki" {
		return false
	}
	b, ok := n.described(name)
	return ok && b.Local["host"] == "1"
}

// hostInput takes a line typed in the host's window. It runs before the local
// /relay and /web commands, so none of them can act on this computer from
// there. It reports whether the line was dealt with.
func (a *app) hostInput(text string) bool {
	n, name := a.selected.n, a.selected.name
	if !n.isHostWindow(name) {
		return false
	}
	keep := func(message string) bool {
		a.message(message)
		a.input.SetText(text)
		return true
	}
	usage := "Ask the host with /relay " + strings.Join(relayapi.HostReports, "|")
	if strings.TrimSpace(text) == "" {
		return true
	}
	if !strings.HasPrefix(text, "/") || strings.HasPrefix(text, "//") {
		return keep(usage)
	}
	cmd, args, ok := localAccess(text)
	if !ok || cmd == "/remote" {
		return false
	}
	if cmd != "/relay" || len(args) > 1 {
		return keep("Run that on the host · " + usage)
	}
	report := "status"
	if len(args) == 1 {
		report = strings.ToLower(args[0])
	}
	if !slices.Contains(relayapi.HostReports, report) {
		return keep("Run that on the host · " + usage)
	}
	// These lines stay on this computer, below the host's own.
	add := func(lines ...string) {
		if !n.isHostWindow(name) {
			return
		}
		b := n.state.Buffer(name)
		// Never above the host's lines, even when its clock runs ahead.
		for _, line := range lines {
			appendReply(b, line)
		}
		a.chatCache = nil
		a.render()
	}
	add("> /relay " + report)
	a.askHost(n, report, func(title string, rows []string, err string) {
		if err != "" {
			add(err)
			a.message(err)
			return
		}
		add(append([]string{title}, rows...)...)
	})
	return true
}

// hostRows lays a report out in this computer's time zone. A row starts with
// its time when it has one.
func hostRows(reply relayapi.HostReply) []string {
	rows := make([]string, 0, len(reply.Rows))
	for _, row := range reply.Rows {
		text := clean(row.Text)
		if at := row.At.Local(); !row.At.IsZero() {
			layout := "15:04:05"
			if at.Format(time.DateOnly) != time.Now().Format(time.DateOnly) {
				layout = "Jan 2 15:04:05"
			}
			text = at.Format(layout) + "  " + text
		}
		rows = append(rows, text)
	}
	return rows
}
