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
func isVirtual(s selection) bool {
	return isMentions(s) || isScripts(s) || isWindow(s) || isHelp(s) || isConsole(s)
}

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
	a.scriptCode = nil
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

const scriptsKeys = "↑↓ select · Enter load/unload/install · v view code · i install · U upgrade · r reload (or refresh online) · l load · u unload · a autoload · x revoke · Ctrl+W close\nflags: i installed, a autoload, r running, N newer version online · /script upgrade updates all"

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
	if a.scriptCode != nil {
		a.renderScriptCode()
		return
	}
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
	if a.scriptCode != nil {
		return a.scriptCodeKey(e)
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
		case 'v':
			do("view")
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

// finishScriptView puts the code a /script view fetched on screen.
func (a *app) finishScriptView(code scripthost.Code, err error) {
	if err != nil {
		a.message("/script view: " + clean(err.Error()))
		a.render()
		return
	}
	if a.classic() {
		a.previewScript(code)
		return
	}
	a.scriptCode, a.scriptCodeTop, a.scriptCodeLeft = &code, 0, 0
	a.openScripts()
	a.render()
}

const scriptCodeKeys = "↑↓ ←→ PgUp PgDn Home End move · Esc or v back to the list"

// codeView is how many code rows and columns fit under the header and above the
// footer, with the width the line numbers take off.
func (a *app) codeView(c *scripthost.Code) (rows, cols, gutter int) {
	_, _, w, h := a.chat.GetInnerRect()
	if w <= 0 {
		w = a.chatFrame.w
	}
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}
	head := 2
	if c.Note != "" {
		head++
	}
	gutter = len(fmt.Sprint(len(c.Lines))) + 2
	return max(1, h-head-2), max(1, w-gutter), gutter
}

func (a *app) clampCode(c *scripthost.Code) (rows, cols, gutter int) {
	rows, cols, gutter = a.codeView(c)
	widest := 0
	for _, l := range c.Lines {
		widest = max(widest, len([]rune(l)))
	}
	a.scriptCodeTop = max(0, min(a.scriptCodeTop, len(c.Lines)-rows))
	a.scriptCodeLeft = max(0, min(a.scriptCodeLeft, widest-cols))
	return
}

func (a *app) renderScriptCode() {
	c := a.scriptCode
	rows, cols, gutter := a.clampCode(c)
	title := tview.Escape(clean(c.Name))
	if c.Version != "" {
		title += " " + tview.Escape(clean(c.Version))
	}
	lines := []string{"[::b]" + title + "[::-] · " + tview.Escape(clean(c.Where))}
	if c.Note != "" {
		lines = append(lines, "[::d]"+tview.Escape(clean(c.Note))+"[::-]")
	}
	lines = append(lines, "")
	end := min(len(c.Lines), a.scriptCodeTop+rows)
	for i := a.scriptCodeTop; i < end; i++ {
		r := []rune(c.Lines[i])
		if a.scriptCodeLeft < len(r) {
			r = r[a.scriptCodeLeft:]
		} else {
			r = nil
		}
		if len(r) > cols {
			r = r[:cols]
		}
		lines = append(lines, fmt.Sprintf("[::d]%*d [::-] %s", gutter-2, i+1, tview.Escape(string(r))))
	}
	shown := "empty"
	if len(c.Lines) > 0 {
		shown = fmt.Sprintf("lines %d-%d of %d", a.scriptCodeTop+1, end, len(c.Lines))
	}
	lines = append(lines, "", "[::d]"+shown+" · "+tview.Escape(scriptCodeKeys)+"[::-]")
	a.chat.SetTitle(" Irkki / " + scriptsName + " / " + tview.Escape(clean(c.Name)) + " ")
	if a.chatSelection == nil {
		a.chat.SetText(strings.Join(lines, "\n"))
		a.chat.ScrollTo(0, 0)
	}
	a.nicks.SetText("")
	a.rendered = a.selected
}

// scriptCodeKey moves around the code on screen. Every key it does not know
// goes to the composer as usual.
func (a *app) scriptCodeKey(e *tcell.EventKey) bool {
	c := a.scriptCode
	rows, _, _ := a.clampCode(c)
	switch e.Key() {
	case tcell.KeyEscape:
		a.scriptCode = nil
	case tcell.KeyUp:
		a.scriptCodeTop--
	case tcell.KeyDown:
		a.scriptCodeTop++
	case tcell.KeyPgUp:
		a.scriptCodeTop -= rows - 1
	case tcell.KeyPgDn:
		a.scriptCodeTop += rows - 1
	case tcell.KeyHome:
		a.scriptCodeTop, a.scriptCodeLeft = 0, 0
	case tcell.KeyEnd:
		a.scriptCodeTop = len(c.Lines)
	case tcell.KeyLeft:
		a.scriptCodeLeft -= 8
	case tcell.KeyRight:
		a.scriptCodeLeft += 8
	case tcell.KeyRune:
		switch e.Rune() {
		case 'q', 'v':
			a.scriptCode = nil
		case 'k':
			a.scriptCodeTop--
		case 'j':
			a.scriptCodeTop++
		case 'h':
			a.scriptCodeLeft -= 8
		case 'l':
			a.scriptCodeLeft += 8
		case 'g':
			a.scriptCodeTop = 0
		case 'G':
			a.scriptCodeTop = len(c.Lines)
		default:
			return false
		}
	default:
		return false
	}
	a.render()
	return true
}
