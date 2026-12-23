//go:build cgo && !ci

package gioui

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	"gioui.org/widget"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
	"github.com/rnocx/irkki/internal/session"
)

// connectDialog is the Connections window: a list of profiles on the left and
// the editor of the selected one on the right. Edits save themselves.
type connectDialog struct {
	open   bool
	filter widget.Editor
	sel    string        // id of the selected profile
	draft  *core.Profile // a new profile that has no name and server yet
	loaded string        // id the form currently holds
	form   connForm
	tab    int

	list, body, tabList        widget.List
	tabBtns                    [tabCount]widget.Clickable
	rowBtns                    map[string]*widget.Clickable
	newBtn, primary, secondary widget.Clickable
	extra, delBtn, advDel      widget.Clickable
	delYes, delNo              widget.Clickable
	unlockBtn                  widget.Clickable
	confirmDelete              bool
	narrow                     bool // a window under 940 dp: rows drop the kind tag
	scrollToSel                bool

	// autosave
	sig     string
	dirty   bool
	dirtyAt time.Time
	errList []formErr
	errs    map[string]string
	saveErr string
	unlock  *credentials.Vault // saved passwords are locked and a save is waiting
	clock   func() time.Time
}

func (c *connectDialog) now() time.Time {
	if c.clock != nil {
		return c.clock()
	}
	return time.Now()
}

// tone picks the colour of a state label.
type tone int

const (
	toneOK   tone = iota // connected
	toneWarn             // connecting, retrying, paused
	toneIdle             // offline
	toneBad              // failed
)

// connState is the short state label of a profile and its tone.
func connState(ph session.Phase, paused bool) (string, tone) {
	switch {
	case ph == session.PhaseConnected:
		return "Online", toneOK
	case ph == session.PhaseConnecting:
		return "Connecting", toneWarn
	case ph == session.PhaseReconnecting:
		return "Retrying", toneWarn
	case paused:
		return "Paused", toneWarn
	}
	return "Offline", toneIdle
}

func (a *App) toneColor(t tone) color.NRGBA {
	switch t {
	case toneOK:
		return a.col.Accent
	case toneWarn:
		return a.col.ANSI[3]
	case toneBad:
		return a.col.ANSI[1]
	}
	return a.col.Muted
}

// connAction is a button of the window header.
type connAction int

const (
	actNone connAction = iota
	actConnect
	actOpen
	actDisconnect
	actDuplicate
	actResume
)

func (c connAction) label() string {
	return [...]string{"", "Connect", "Open", "Disconnect", "Duplicate", "Resume retry"}[c]
}

// actionsFor is what the header offers for a profile in a state: the main
// button, the second one, and for a paused retry a third.
func actionsFor(ph session.Phase, paused, draft bool) (primary, secondary, extra connAction) {
	switch {
	case draft:
		return actConnect, actNone, actNone
	case paused:
		return actResume, actDisconnect, actOpen
	case ph != session.PhaseOffline:
		return actOpen, actDisconnect, actNone
	}
	return actConnect, actDuplicate, actNone
}

// connRow is one profile in the list.
type connRow struct {
	id     string
	p      core.Profile
	n      *network // nil for a profile that is not saved yet
	phase  session.Phase
	paused bool
}

func (r connRow) active() bool { return r.phase != session.PhaseOffline || r.paused }

func (r connRow) matches(q string) bool {
	if q == "" {
		return true
	}
	k := connKinds[kindOf(r.p)]
	hay := strings.ToLower(strings.Join([]string{r.p.Name, profileHost(r.p), r.p.Nick, k.tag, k.label}, " "))
	for _, w := range strings.Fields(strings.ToLower(q)) {
		if !strings.Contains(hay, w) {
			return false
		}
	}
	return true
}

// connRows lists the profiles that match the filter, split into those in use
// and those that are only saved. A new profile that is not saved yet is the
// first of the saved ones.
func (a *App) connRows() (active, saved []connRow) {
	c := &a.connect
	q := strings.TrimSpace(c.filter.Text())
	if c.draft != nil {
		r := connRow{id: c.draft.ID, p: a.draftView()}
		if r.matches(q) {
			saved = append(saved, r)
		}
	}
	for _, n := range a.networks() {
		if n.Parent != nil || n.ID == "" {
			continue
		}
		r := connRow{id: n.ID, p: n.edited(), n: n, phase: n.Phase(), paused: n.Phase() == session.PhaseOffline && n.RetryPaused()}
		if !r.matches(q) {
			continue
		}
		if r.active() {
			active = append(active, r)
		} else {
			saved = append(saved, r)
		}
	}
	return active, saved
}

// draftView is the new profile as typed so far, for its row in the list.
func (a *App) draftView() core.Profile {
	c := &a.connect
	p, _ := c.form.build(*c.draft, nil)
	if p.Name == "" {
		p.Name = "New connection"
	}
	return p
}

// connVisible is the list order: Active, then Saved.
func (a *App) connVisible() []connRow {
	act, sav := a.connRows()
	return append(act, sav...)
}

// connCounts are the numbers in the window subtitle.
func (a *App) connCounts() (connected, saved int) {
	for _, n := range a.networks() {
		if n.Parent != nil || n.ID == "" {
			continue
		}
		if n.Phase() == session.PhaseConnected {
			connected++
		} else {
			saved++
		}
	}
	return connected, saved
}

func (a *App) connRow(id string) (connRow, bool) {
	c := &a.connect
	if c.draft != nil && c.draft.ID == id {
		return connRow{id: id, p: *c.draft}, true
	}
	if n := a.netOf(a.mgr.Network(id)); n != nil && n.Parent == nil {
		return connRow{id: id, p: n.edited(), n: n, phase: n.Phase(), paused: n.Phase() == session.PhaseOffline && n.RetryPaused()}, true
	}
	return connRow{}, false
}

// selRow is the selected profile.
func (a *App) selRow() (connRow, bool) { return a.connRow(a.connect.sel) }

// openConnect shows the Connections window. id selects a profile; without one
// the window keeps its last selection, or starts at the top of the list.
func (a *App) openConnect(id string) {
	c := &a.connect
	if c.open && id == "" {
		return
	}
	if n := a.netOf(a.mgr.Network(id)); n != nil {
		for n.Parent != nil { // a bouncer's network opens its bouncer
			n = a.netOf(n.Parent)
		}
		id = n.ID
	}
	c.open = true
	c.filter.SingleLine, c.filter.Submit = true, true
	c.filter.SetText("")
	c.confirmDelete, c.saveErr, c.unlock = false, "", nil
	c.tab = tabGeneral
	if _, ok := a.connRow(id); id != "" && ok {
		a.selectConn(id)
	} else if _, ok := a.connRow(c.sel); !ok || c.sel == "" {
		if rows := a.connVisible(); len(rows) > 0 {
			a.selectConn(rows[0].id)
		} else {
			a.newConn()
		}
	} else {
		a.selectConn(c.sel)
	}
	a.focusTag = &c.filter
}

// closeConnect saves what is pending and hides the window.
func (a *App) closeConnect() {
	c := &a.connect
	a.flushForm(false, nil)
	c.open = false
	c.confirmDelete = false
	a.wantFocus = true
}

// selectConn switches the editor to another profile, saving the previous one
// first.
func (a *App) selectConn(id string) {
	c := &a.connect
	if c.loaded != "" && c.loaded != id {
		a.flushForm(false, nil)
		if c.draft != nil && c.draft.ID == c.loaded {
			c.draft = nil // never filled in
		}
	}
	r, ok := a.connRow(id)
	if !ok {
		c.sel, c.loaded = "", ""
		return
	}
	c.sel = id
	c.scrollToSel = true
	if c.loaded != id {
		c.loaded = id
		c.form.load(r.p)
		c.sig = c.form.signature()
		c.dirty, c.saveErr, c.unlock = false, "", nil
		c.confirmDelete = false
		c.errList, c.errs = nil, nil
		c.body.ScrollTo(0)
	}
}

// moveSel moves the selection through the visible list.
func (a *App) moveSel(delta int) {
	rows := a.connVisible()
	if len(rows) == 0 {
		return
	}
	i := 0
	for j, r := range rows {
		if r.id == a.connect.sel {
			i = j + delta
			if delta == 0 {
				i = j
			}
		}
	}
	a.selectConn(rows[min(max(i, 0), len(rows)-1)].id)
}

// newConn starts a profile that is saved once it has a name and a server.
func (a *App) newConn() {
	c := &a.connect
	a.flushForm(false, nil)
	if c.draft != nil { // reuse the empty draft instead of stacking them
		a.selectConn(c.draft.ID)
		c.tab = tabGeneral
		a.focusTag = &c.form.name
		return
	}
	p := core.Profile{ID: newProfileID(), Nick: "irkki_guest", Reconnect: true}
	c.draft = &p
	c.filter.SetText("")
	a.selectConn(p.ID)
	c.form.port.SetText(defaultPort(true))
	c.sig = c.form.signature()
	c.tab = tabGeneral
	a.focusTag = &c.form.name
}

// uniqueName finds a name no other profile uses, from base.
func (a *App) uniqueName(base string) string {
	name := base
	for i := 2; a.nameTaken(name, ""); i++ {
		name = fmt.Sprintf("%s %d", base, i)
	}
	return name
}

// nameTaken reports whether another profile (not exceptID) has this name.
func (a *App) nameTaken(name, exceptID string) bool {
	for _, n := range a.networks() {
		if n.Parent == nil && n.ID != exceptID && strings.EqualFold(n.edited().Name, name) {
			return true
		}
	}
	return false
}

// duplicateConn saves a copy of the selected profile, without its passwords.
func (a *App) duplicateConn() {
	c := &a.connect
	r, ok := a.selRow()
	if !ok || r.n == nil {
		return
	}
	a.flushForm(false, nil)
	r, _ = a.selRow()
	p := r.p
	p.ID = newProfileID()
	p.Name = a.uniqueName(strings.TrimSpace(p.Name) + " copy")
	p.Password, p.SSHSecret, p.RelayTOTP = "", "", ""
	p.RememberPassword, p.RememberSSH, p.ConnectOnStart = false, false, false
	p.BufferOrder, p.ClosedBuffers, p.HiddenBuffers, p.MutedBuffers, p.QuietBuffers = nil, nil, nil, nil, nil
	p.ReadMarkers, p.NetworkSettings = nil, nil
	a.commitProfile(core.Profile{}, p, "", false, nil)
	a.selectConn(p.ID)
	c.tab = tabGeneral
	a.focusTag = &c.form.name
}

// deleteConn removes the selected profile from the configuration and the
// session. A profile that is in use has to be disconnected first.
func (a *App) deleteConn() {
	c := &a.connect
	r, ok := a.selRow()
	c.confirmDelete = false
	if !ok {
		return
	}
	if r.n == nil { // a draft that was never saved
		c.draft, c.loaded, c.sel = nil, "", ""
		a.selectFirst()
		return
	}
	if r.active() {
		c.saveErr = "Disconnect this connection before deleting it."
		return
	}
	id := r.id
	rows := a.connVisible()
	next := ""
	for i, o := range rows {
		if o.id == id {
			switch {
			case i+1 < len(rows):
				next = rows[i+1].id
			case i > 0:
				next = rows[i-1].id
			}
		}
	}
	if a.mgr.Persist {
		a.saves.add(func() {
			err := core.UpdateConfig(func(cfg *core.Config) error {
				out := cfg.Profiles[:0]
				for _, q := range cfg.Profiles {
					if q.ID != id {
						out = append(out, q)
					}
				}
				cfg.Profiles = out
				return nil
			})
			if err != nil {
				a.update(func() { c.saveErr = "Not deleted: " + err.Error() })
			}
		})
	}
	c.loaded, c.sel = "", ""
	a.mgr.Remove(r.n.Network)
	if next != "" {
		a.selectConn(next)
	} else {
		a.selectFirst()
	}
}

// selectFirst selects the top of the list, or starts a new profile when there
// is none.
func (a *App) selectFirst() {
	if rows := a.connVisible(); len(rows) > 0 {
		a.selectConn(rows[0].id)
		return
	}
	a.newConn()
}

// runAction does what a header button says for the selected profile.
func (a *App) runAction(act connAction) {
	r, ok := a.selRow()
	if !ok {
		return
	}
	switch act {
	case actOpen:
		if r.n != nil {
			a.closeConnect()
			a.selectBuffer(r.n, "Server")
		}
	case actDisconnect:
		if r.n != nil {
			a.flushForm(false, nil)
			a.disconnect(r.n)
		}
	case actResume:
		if r.n != nil {
			r.n.ResumeRetry()
		}
	case actDuplicate:
		a.duplicateConn()
	case actConnect:
		a.connectConn()
	}
}

// primaryAction is Enter: the main button of the selected profile.
func (a *App) primaryAction() {
	if r, ok := a.selRow(); ok {
		p, _, _ := actionsFor(r.phase, r.paused, r.n == nil)
		a.runAction(p)
	}
}

// connectConn saves the form, then connects the selected profile and shows
// its Server buffer.
func (a *App) connectConn() {
	c := &a.connect
	a.flushForm(true, func(ok bool) {
		r, found := a.selRow()
		if !ok || !found || r.n == nil {
			return
		}
		n := r.n
		typed := c.form.pass.Text()
		known := n.edited().Password != "" || n.edited().RememberPassword
		if errs := connectErrors(n.edited(), typed, known); len(errs) > 0 {
			c.errList, c.errs = append(c.errList[:0], errs...), firstErrs(errs)
			c.tab = errs[0].tab
			return
		}
		n.adoptSaved()
		n.Secret = typed
		// Behind the pending writes, so a password reaches the store before
		// connectSaved reads it back.
		a.saves.add(func() {
			a.update(func() {
				a.connectSaved(n)
				a.closeConnectNoFlush()
			})
		})
	})
}

// closeConnectNoFlush hides the window without saving again.
func (a *App) closeConnectNoFlush() {
	a.connect.open = false
	a.connect.confirmDelete = false
	a.wantFocus = true
}

// connectEscape is Esc: first back out of a pending delete, then close.
func (a *App) connectEscape() {
	c := &a.connect
	if c.confirmDelete {
		c.confirmDelete = false
		return
	}
	a.closeConnect()
}

// startupConnections connects every profile that asks to start with Irkki and
// reports how many it started.
func (a *App) startupConnections() int {
	var first *network
	started := 0
	for _, n := range a.networks() {
		if n.Parent == nil && n.Profile.ConnectOnStart {
			a.connectSaved(n)
			if first == nil {
				first = n
			}
			started++
		}
	}
	if first != nil {
		a.selectBuffer(first, "Server") // connecting several leaves the first one showing
	}
	return started
}

func (c *connectDialog) rowBtn(id string) *widget.Clickable {
	if c.rowBtns == nil {
		c.rowBtns = map[string]*widget.Clickable{}
	}
	b, ok := c.rowBtns[id]
	if !ok {
		b = new(widget.Clickable)
		c.rowBtns[id] = b
	}
	return b
}
