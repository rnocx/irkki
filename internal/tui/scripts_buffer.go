package tui

import (
	"fmt"
	"strings"

	"github.com/rnocx/irkki/internal/scripthost"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// scriptsName is the global virtual "Scripts" buffer: every script on disk with
// its state, and keys to load, unload, reload and autoload them. Like Mentions
// it has no input of its own.
const scriptsName = "Scripts"
const globalScriptsID = "__irkki_scripts__"

func isScripts(s selection) bool {
	return s.n != nil && s.name == scriptsName && s.n.profile.ID == globalScriptsID
}

// isVirtual reports a buffer that belongs to Irkki, not to a network: scripts
// must not see it as a place to send to or read from.
func isVirtual(s selection) bool { return isMentions(s) || isScripts(s) || isWindow(s) }

func (a *app) scriptsSelection() selection { return selection{a.scriptsNet, scriptsName} }

// openScripts shows the Scripts buffer, putting it back in the buffer list if
// it was closed.
func (a *app) openScripts() {
	if a.scripts == nil {
		a.message("Scripting is unavailable: no config folder")
		return
	}
	if a.visual.HideScripts {
		a.visual.HideScripts = false
		a.saveVisual()
	}
	a.selectBuffer(a.scriptsSelection())
}

// closeScripts hides the Scripts buffer from the buffer list, and remembers
// that. /script opens it again.
func (a *app) closeScripts() {
	a.visual.HideScripts = true
	a.saveVisual()
	a.leaveScripts()
	a.message("Scripts closed · /script opens it again")
}

// leaveScripts moves off the Scripts buffer: back to where the user was, or the
// first network.
func (a *app) leaveScripts() {
	if !isScripts(a.selected) {
		return
	}
	back := a.previous
	if back.n == nil || isVirtual(back) || back.n.state == nil {
		back = selection{}
		if len(a.networks) > 0 {
			back = selection{a.networks[0], "Server"}
		}
	}
	if back.n == nil {
		a.selected = selection{}
		a.render()
		return
	}
	a.selectBuffer(back)
}

const scriptsKeys = "↑↓ select · Enter load/unload/install · i install · U upgrade · r reload (or refresh online) · l load · u unload · a autoload · x revoke · Ctrl+W close\nflags: i installed, a autoload, r running, N newer version online · /script upgrade updates all"

func scriptState(s scriptRow) string { return scripthost.State(s) }

// scriptRow is what the buffer shows for one script.
type scriptRow = scripthost.Row

func (a *app) scriptRows() []scriptRow {
	if a.scriptBusy {
		return a.scriptRowsCache
	}
	return scripthost.Rows(a.scripts)
}

// scriptsIndex is the selected row, found by name so it survives a reload.
func (a *app) scriptsIndex(rows []scriptRow) int {
	for i, r := range rows {
		if r.Name == a.scriptsCursor {
			return i
		}
	}
	if len(rows) > 0 {
		a.scriptsCursor = rows[0].Name
	}
	return 0
}

func (a *app) renderScripts() {
	rows := a.scriptRows()
	cur := a.scriptsIndex(rows)
	lines := []string{}
	if len(rows) == 0 {
		root := ""
		if a.scripts != nil {
			root = a.scripts.Root
		}
		lines = append(lines, "No scripts yet. Put a .lua file in "+tview.Escape(clean(root)), "and press r to refresh, or see docs/writing-scripts.md.")
	} else {
		lines = append(lines, fmt.Sprintf("  %-4s %-6s %-13s %-16s %-8s %-6s %s", "flag", "where", "state", "name", "version", "needs", "description"))
	}
	for i, r := range rows {
		needs := strings.Join(r.Permissions, ",")
		text := fmt.Sprintf("%s %-6s %-13s %-16s %-8s %-6s %s", scripthost.Flags(r), clean(r.Source), scriptState(r), truncateFSet(clean(r.Name), 16), truncateFSet(clean(r.Version), 8), truncateFSet(clean(needs), 6), clean(r.Description))
		if r.Err != "" {
			text += "  ! " + clean(r.Err)
		}
		if w := a.chatFrame.w - 4; w > 0 {
			text = truncateFSet(text, w)
		}
		if i == cur {
			lines = append(lines, "[::r]> "+tview.Escape(text)+"[::-]")
		} else {
			lines = append(lines, "  "+tview.Escape(text))
		}
	}
	if a.scripts != nil {
		if e := a.scripts.OnlineError(); e != "" {
			lines = append(lines, "", "Online scripts unavailable: "+tview.Escape(clean(e)))
		}
	}
	lines = append(lines, "", "[::d]"+tview.Escape(scriptsKeys)+"[::-]")
	a.chat.SetTitle(" Irkki / " + scriptsName + " ")
	if a.chatSelection == nil {
		a.chat.SetText(strings.Join(lines, "\n"))
		_, _, _, h := a.chat.GetInnerRect()
		a.chat.ScrollTo(max(0, cur+1-h/2), 0)
	}
	a.nicks.SetText("")
	a.rendered = a.selected
}

// scriptsKey handles a key in the Scripts buffer. It only acts while the
// composer is empty, so typing a slash command still works.
func (a *app) scriptsKey(e *tcell.EventKey) bool {
	if !isScripts(a.selected) || a.scripts == nil || a.pages.HasPage("dialog") || a.input.GetText() != "" {
		return false
	}
	rows := a.scriptRows()
	cur := a.scriptsIndex(rows)
	move := func(d int) {
		if len(rows) > 0 {
			a.scriptsCursor = rows[(cur+d+len(rows))%len(rows)].Name
		}
		a.render()
	}
	do := func(verb string) {
		if len(rows) == 0 {
			return
		}
		a.scriptCommand("/script " + verb + " " + rows[cur].Name)
		a.render()
	}
	switch e.Key() {
	case tcell.KeyUp:
		move(-1)
	case tcell.KeyDown:
		move(1)
	case tcell.KeyEnter:
		if len(rows) > 0 && rows[cur].Remote {
			do("install")
		} else if len(rows) > 0 && rows[cur].Loaded {
			do("unload")
		} else {
			do("load")
		}
	case tcell.KeyRune:
		switch e.Rune() {
		case 'k':
			move(-1)
		case 'j':
			move(1)
		case 'l':
			do("load")
		case 'u':
			do("unload")
		case 'i':
			do("install")
		case 'U':
			if len(rows) > 0 && rows[cur].Latest != "" {
				do("update")
			} else {
				a.scriptCommand("/script upgrade")
			}
		case 'r':
			if len(rows) == 0 || rows[cur].Remote {
				a.scriptCommand("/script available")
				a.render()
			} else {
				do("reload")
			}
		case 'a':
			if len(rows) > 0 && rows[cur].Enabled {
				do("unautoload")
			} else {
				do("autoload")
			}
		case 'x':
			do("revoke")
		default:
			return false
		}
	default:
		return false
	}
	return true
}
