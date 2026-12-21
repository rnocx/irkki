//go:build cgo && !ci

package gioui

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"image"
	"io"
	"net"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/crashlog"
	"github.com/rnocx/irkki/internal/credentials"
	"github.com/rnocx/irkki/internal/session"
)

// modal draws a panel over a dimmed window. A press outside the panel is
// reported through the returned bool; presses inside never reach the UI below.
func (a *App) modal(gtx layout.Context, width unit.Dp, top unit.Dp, content layout.Widget) (outside bool) {
	size := gtx.Constraints.Max
	scrim := a.col.Bg
	scrim.A = 190
	fill(gtx, scrim, size)
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &a.scrim)
	area.Pop()
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &a.scrim, Kinds: pointer.Press}); !ok {
			break
		}
		outside = true
	}
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &a.panelTag, Kinds: pointer.Press}); !ok {
			break
		}
	}
	w := min(gtx.Dp(width), size.X-gtx.Dp(32))
	pgtx := gtx
	pgtx.Constraints = layout.Constraints{Max: image.Pt(w, size.Y-gtx.Dp(top)-gtx.Dp(24))}
	m := op.Record(gtx.Ops)
	dims := layout.UniformInset(20).Layout(pgtx, content)
	call := m.Stop()
	off := image.Pt((size.X-dims.Size.X)/2, gtx.Dp(top))
	defer op.Offset(off).Push(gtx.Ops).Pop()
	fillRound(gtx, mix(a.col.Bg, a.col.Panel, .8), dims.Size, gtx.Dp(14))
	strokeRound(gtx, a.col.Border, dims.Size, gtx.Dp(14), gtx.Dp(1))
	panel := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &a.panelTag)
	panel.Pop()
	call.Add(gtx.Ops)
	return outside
}

// ---- notice ----------------------------------------------------------------

type noticeState struct {
	title, text string
	// copyText, when set, adds a Copy button that puts it on the clipboard.
	copyText string
	ok, copy widget.Clickable
	mono     bool
}

// showCrash tells the user the last run ended in a crash and where the report is.
func (a *App) showCrash(report, path string) {
	lines := strings.Split(strings.TrimSpace(crashlog.Excerpt(report, path)), "\n")
	shown := lines
	if len(shown) > 14 {
		shown = append(shown[:14:14], "…")
	}
	a.notice = &noticeState{
		title:    "Irkki closed unexpectedly last time",
		text:     "This is what it recorded. The full report is saved to " + path + ".1\n\n" + strings.Join(shown, "\n"),
		copyText: crashlog.Excerpt(report, path),
		mono:     true,
	}
}

func (a *App) showNotice(title, text string) { a.notice = &noticeState{title: title, text: text} }

func (a *App) layoutNotice(gtx layout.Context) {
	n := a.notice
	if n.ok.Clicked(gtx) {
		a.notice = nil
		a.wantFocus = true
		return
	}
	if n.copy.Clicked(gtx) {
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(n.copyText))})
	}
	width := unit.Dp(440)
	if n.mono {
		width = 760
	}
	if a.modal(gtx, width, 120, func(gtx layout.Context) layout.Dimensions {
		body := a.sans(14, a.col.Fg, n.text)
		if n.mono {
			body = a.mono(12, a.col.Fg, n.text)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(a.bold(16, a.col.Fg, n.title).Layout),
			layout.Rigid(spacer(0, 10)),
			layout.Rigid(body.Layout),
			layout.Rigid(spacer(0, 16)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return rightAlign(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if n.copyText == "" {
								return layout.Dimensions{}
							}
							return layout.Inset{Right: 8}.Layout(gtx, a.button(&n.copy, "Copy", false))
						}),
						layout.Rigid(a.button(&n.ok, "OK", true)),
					)
				})
			}),
		)
	}) {
		a.notice = nil
		a.wantFocus = true
	}
}

// button draws a pill button.
func (a *App) button(c *widget.Clickable, label string, primary bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			bg, fg := a.col.Hover, a.col.Fg
			if primary {
				bg, fg = a.col.Accent, a.col.Bg
			}
			if c.Hovered() && !primary {
				bg = mix(bg, a.col.Fg, .08)
			}
			return background(gtx, bg, 16, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 18, Right: 18, Top: 7, Bottom: 7}.Layout(gtx, a.bold(13, fg, label).Layout)
			})
		})
	}
}

// ---- switcher --------------------------------------------------------------

type switcherState struct {
	open    bool
	ed      widget.Editor
	sel     int
	results []bufferRef
	labels  []string
	rows    []widget.Clickable
}

func (a *App) openSwitcher() {
	s := &a.switcher
	s.open = true
	s.ed.SingleLine, s.ed.Submit = true, true
	s.ed.SetText("")
	s.sel = 0
	a.focusTag = &s.ed
}

func (a *App) closeSwitcher() {
	a.switcher.open = false
	a.wantFocus = true
}

// refreshSwitcher ranks all buffers against the query with core.RankFuzzy.
func (a *App) refreshSwitcher() {
	s := &a.switcher
	refs := a.allBuffers()
	labels := make([]string, len(refs))
	for i, r := range refs {
		labels[i] = r.net.Label() + " · " + r.name
	}
	order := core.RankFuzzy(s.ed.Text(), labels)
	s.results, s.labels = s.results[:0], s.labels[:0]
	for _, i := range order {
		s.results = append(s.results, refs[i])
		s.labels = append(s.labels, labels[i])
	}
	if len(s.rows) < len(s.results) {
		s.rows = append(s.rows, make([]widget.Clickable, len(s.results)-len(s.rows))...)
	}
	s.sel = min(max(s.sel, 0), max(len(s.results)-1, 0))
}

func (a *App) pickSwitcher(i int) {
	s := &a.switcher
	if i >= 0 && i < len(s.results) {
		r := s.results[i]
		a.closeSwitcher()
		a.selectBuffer(r.net, r.name)
		return
	}
	a.closeSwitcher()
}

func (a *App) layoutSwitcher(gtx layout.Context) {
	s := &a.switcher
	for {
		ev, ok := s.ed.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.SubmitEvent:
			a.refreshSwitcher()
			a.pickSwitcher(s.sel)
			return
		case widget.ChangeEvent:
			s.sel = 0
		}
	}
	a.refreshSwitcher()
	if a.modal(gtx, 520, 110, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				ed := material.Editor(a.th, &s.ed, "Switch to buffer…")
				ed.Font.Typeface = monoTypeface
				ed.TextSize = 15
				ed.Color, ed.HintColor, ed.SelectionColor = a.col.Fg, a.col.Muted, a.col.Selection
				return layout.Inset{Bottom: 10}.Layout(gtx, ed.Layout)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return hline(gtx, a.col.Border) }),
			layout.Rigid(spacer(0, 6)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				n := min(len(s.results), 12)
				if n == 0 {
					return a.sans(14, a.col.Muted, "No matching buffer").Layout(gtx)
				}
				children := make([]layout.FlexChild, n)
				for i := 0; i < n; i++ {
					i := i
					children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.switcherRow(gtx, i) })
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			}),
		)
	}) {
		a.closeSwitcher()
	}
}

func (a *App) switcherRow(gtx layout.Context, i int) layout.Dimensions {
	s := &a.switcher
	if s.rows[i].Clicked(gtx) {
		a.pickSwitcher(i)
	}
	r := s.results[i]
	b := r.net.State.Buffer(r.name)
	return s.rows[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		row := func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 10, Right: 10, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return oneLine(a.mono(14, a.col.Fg, s.labels[i])).Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						switch {
						case b.Highlights > 0:
							return a.badge(gtx, b.Highlights, true)
						case b.Unread > 0:
							return a.badge(gtx, b.Unread, false)
						}
						return layout.Dimensions{}
					}),
				)
			})
		}
		if i == s.sel {
			return background(gtx, a.col.Selection, 8, row)
		}
		return row(gtx)
	})
}

// ---- connection dialog ------------------------------------------------------

type connectDialog struct {
	open                                   bool
	saved                                  []core.Profile
	sel                                    int // index into saved, -1 for a new connection
	name, addr, nick, sasl, pass, channels widget.Editor
	tls, remember, reconnect               widget.Bool
	chips                                  []widget.Clickable
	newChip, connectBtn, saveBtn           widget.Clickable
	cancelBtn, deleteBtn, disconnectBtn    widget.Clickable
	resumeBtn                              widget.Clickable
	kind                                   int // index into connKinds
	kindChips                              [5]widget.Clickable
	err                                    string
	tr                                     transportForm
	scroll                                 widget.List
	busy                                   bool
}

// connKinds are the connection types the dialog can create.
var connKinds = []struct{ label, backend, bouncer string }{
	{"Direct IRC", "", ""},
	{"soju bouncer", "", "soju"},
	{"ZNC bouncer", "", "znc"},
	{"WeeChat relay", "weechat", ""},
	{"Injected API", "injected-api", ""},
}

func kindOf(p core.Profile) int {
	for i, k := range connKinds {
		if k.backend == p.Backend && k.bouncer == p.Bouncer {
			return i
		}
	}
	return 0
}

func (c *connectDialog) relay() bool { return connKinds[c.kind].backend != "" }

func newProfileID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// openConnect shows the Ctrl+N dialog, preselecting a saved profile by id.
func (a *App) openConnect(id string) {
	c := &a.connect
	c.open, c.err, c.busy = true, "", false
	c.saved = nil
	if !a.demo { // the demo never reads the user's configuration
		cfg, _ := core.LoadConfig()
		for _, p := range cfg.Profiles {
			if p.ParentID == "" {
				c.saved = append(c.saved, p)
			}
		}
	}
	// Profiles that only live in this session (e.g. the demo) are listed too.
	for _, n := range a.networks() {
		found := false
		for _, p := range c.saved {
			found = found || p.ID == n.Profile.ID
		}
		if !found && n.Profile.ID != "" && n.Parent == nil {
			c.saved = append(c.saved, n.Profile)
		}
	}
	if len(c.chips) < len(c.saved) {
		c.chips = append(c.chips, make([]widget.Clickable, len(c.saved)-len(c.chips))...)
	}
	for _, e := range []*widget.Editor{&c.name, &c.addr, &c.nick, &c.sasl, &c.pass, &c.channels} {
		e.SingleLine = true
	}
	c.pass.Mask = '•'
	c.tr.init()
	c.tr.tab = 0
	c.sel = -1
	for i, p := range c.saved {
		if p.ID == id {
			c.sel = i
		}
	}
	if c.sel < 0 && id == "" && len(c.saved) > 0 && len(a.listedNetworks()) == 0 {
		c.sel = 0
	}
	a.loadProfileFields()
	a.focusTag = &c.name
}

func (a *App) loadProfileFields() {
	c := &a.connect
	p := core.Profile{Name: "New network", Address: "irc.libera.chat:6697", Nick: "irkki_guest", Reconnect: true}
	if c.sel >= 0 && c.sel < len(c.saved) {
		p = c.saved[c.sel]
	}
	c.name.SetText(p.Name)
	c.addr.SetText(p.Address)
	c.nick.SetText(p.Nick)
	c.sasl.SetText(p.SASLUser)
	c.pass.SetText("")
	c.channels.SetText(strings.Join(p.Channels, " "))
	c.tls.Value = !p.DisableTLS
	c.remember.Value = p.RememberPassword
	c.reconnect.Value = p.Reconnect
	c.kind = kindOf(p)
	c.tr.load(p)
	c.err = ""
}

func (a *App) closeConnect() {
	a.connect.open = false
	a.wantFocus = true
}

// buildProfile validates the form the way the Fyne dialog does.
func (c *connectDialog) buildProfile() (core.Profile, error) {
	var p core.Profile
	if c.sel >= 0 && c.sel < len(c.saved) {
		p = c.saved[c.sel]
	}
	p.Name = strings.TrimSpace(c.name.Text())
	p.Address = strings.TrimSpace(c.addr.Text())
	p.Nick = strings.TrimSpace(c.nick.Text())
	p.SASLUser = strings.TrimSpace(c.sasl.Text())
	p.Channels = strings.Fields(strings.ReplaceAll(c.channels.Text(), ",", " "))
	p.DisableTLS = !c.tls.Value
	p.RememberPassword = c.remember.Value
	p.Reconnect = c.reconnect.Value
	p.Backend, p.Bouncer = connKinds[c.kind].backend, connKinds[c.kind].bouncer
	if c.relay() {
		// A relay is reached by URL and has no IRC nickname of its own.
		if p.Name == "" || !strings.Contains(p.Address, "://") {
			return p, errors.New("enter a name and the relay URL, such as wss://host:9001/api")
		}
		if p.Nick == "" {
			p.Nick = "irkki"
		}
		p.Channels, p.SASLUser = nil, ""
	} else if _, _, err := net.SplitHostPort(p.Address); err != nil || p.Name == "" || p.Nick == "" || strings.ContainsAny(p.Nick, " \r\n\x00:") {
		return p, errors.New("enter a name, host:port and valid nickname")
	}
	if len(p.Channels) > 20 {
		return p, errors.New("up to 20 autojoin channels are supported")
	}
	for _, ch := range p.Channels {
		if !isChannel(ch) || strings.ContainsAny(ch, " \r\n\x00:") {
			return p, errors.New("invalid autojoin channel " + ch)
		}
	}
	if p.Bouncer != "" && (p.SASLUser == "" || strings.ContainsAny(p.SASLUser, "/ \r\n\x00:")) {
		return p, errors.New("enter the bouncer username without /network and its password")
	}
	if err := c.tr.apply(&p); err != nil {
		c.tr.tab = 1
		return p, err
	}
	if p.ID == "" {
		p.ID = newProfileID()
	}
	return p, nil
}

func (a *App) submitConnect(connect bool) {
	c := &a.connect
	if c.busy {
		return
	}
	p, err := c.buildProfile()
	if err != nil {
		c.err = err.Error()
		return
	}
	for i, old := range c.saved {
		if old.ID != p.ID && strings.EqualFold(old.Name, p.Name) && i >= 0 {
			c.err = "choose a unique connection name"
			return
		}
	}
	var old core.Profile
	if c.sel >= 0 && c.sel < len(c.saved) {
		old = c.saved[c.sel]
	}
	secret := c.pass.Text()
	c.busy = true
	needStore := p.RememberPassword || old.RememberPassword
	go func() {
		store, vault, storeErr := a.resolveStore()
		a.update(func() {
			fail := func(msg string) { c.busy, c.err = false, msg }
			switch {
			case needStore && storeErr != nil:
				fail(storeErr.Error())
			case needStore && vault != nil && !vault.Unlocked():
				a.unlockVault(vault, func(ok bool) {
					if !ok {
						fail("Saved passwords are locked, so the password was not saved.")
						return
					}
					a.finishConnect(old, p, secret, connect, store)
				})
			default:
				a.finishConnect(old, p, secret, connect, store)
			}
		})
	}()
}

// finishConnect writes the profile and password, then connects if asked.
func (a *App) finishConnect(old, p core.Profile, secret string, connect bool, store credentials.Store) {
	c := &a.connect
	go func() {
		err := a.persistProfile(store, old, &p, &secret, connect)
		a.update(func() {
			c.busy = false
			if err != nil {
				c.err = err.Error()
				return
			}
			a.closeConnect()
			if connect {
				a.connectProfile(p, secret)
			} else {
				n := a.netOf(a.mgr.Add(p))
				n.Profile = p
			}
		})
	}()
}

// persistProfile writes the profile (and, if asked, its password) to the
// config file and credential store. It blocks, so it runs off the UI goroutine.
func (a *App) persistProfile(store credentials.Store, old core.Profile, p *core.Profile, secret *string, connect bool) error {
	change, err := core.StageCredentials(store, old, p, secret, connect)
	if err != nil {
		return err
	}
	err = core.UpdateConfig(func(cfg *core.Config) error {
		for i, q := range cfg.Profiles {
			if q.ID == p.ID {
				// Keep per-network buffer state the dialog does not edit.
				p.BufferOrder, p.ClosedBuffers, p.HiddenBuffers = q.BufferOrder, q.ClosedBuffers, q.HiddenBuffers
				p.MutedBuffers, p.QuietBuffers, p.ReadMarkers = q.MutedBuffers, q.QuietBuffers, q.ReadMarkers
				p.NetworkSettings = q.NetworkSettings
				p.Password = q.Password
				cfg.Profiles[i] = *p
				return nil
			}
		}
		cfg.Profiles = append(cfg.Profiles, *p)
		return nil
	})
	if err != nil {
		return errors.Join(err, change.Rollback())
	}
	return change.Commit()
}

func (a *App) deleteSavedProfile() {
	c := &a.connect
	if c.sel < 0 || c.sel >= len(c.saved) || c.busy {
		return
	}
	p := c.saved[c.sel]
	for _, n := range a.networks() {
		if n.Profile.ID == p.ID && n.Phase() != session.PhaseOffline {
			c.err = "Disconnect that network before deleting its saved profile."
			return
		}
	}
	c.busy = true
	go func() {
		err := core.UpdateConfig(func(cfg *core.Config) error {
			out := cfg.Profiles[:0]
			for _, q := range cfg.Profiles {
				if q.ID != p.ID {
					out = append(out, q)
				}
			}
			cfg.Profiles = out
			return nil
		})
		a.update(func() {
			c.busy = false
			if err != nil {
				c.err = err.Error()
				return
			}
			for _, n := range a.networks() {
				if n.Profile.ID == p.ID {
					a.mgr.Remove(n.Network)
					break
				}
			}
			a.openConnect("")
		})
	}()
}

func (a *App) formRow(label string, w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return fixedWidth(gtx, gtx.Dp(150), a.sans(13, a.col.Muted, label).Layout)
				}),
				layout.Flexed(1, w),
			)
		})
	}
}

func (a *App) field(e *widget.Editor, hint string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return background(gtx, mix(a.col.Bg, a.col.Fg, .07), 8, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 10, Right: 10, Top: 7, Bottom: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				ed := material.Editor(a.th, e, hint)
				ed.Font.Typeface = monoTypeface
				ed.TextSize = 13
				ed.Color, ed.HintColor, ed.SelectionColor = a.col.Fg, a.col.Muted, a.col.Selection
				return ed.Layout(gtx)
			})
		})
	}
}

func (a *App) check(b *widget.Bool, label string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		cb := material.CheckBox(a.th, b, label)
		cb.Color = a.col.Fg
		cb.IconColor = a.col.Accent
		cb.TextSize = 13
		cb.Font.Typeface = "Go"
		return cb.Layout(gtx)
	}
}

func (a *App) layoutConnect(gtx layout.Context) {
	c := &a.connect
	for i := range c.saved {
		if c.chips[i].Clicked(gtx) {
			c.sel = i
			a.loadProfileFields()
		}
	}
	if c.newChip.Clicked(gtx) {
		c.sel = -1
		a.loadProfileFields()
	}
	switch {
	case c.cancelBtn.Clicked(gtx):
		a.closeConnect()
		return
	case c.connectBtn.Clicked(gtx):
		a.submitConnect(true)
	case c.saveBtn.Clicked(gtx):
		a.submitConnect(false)
	case c.deleteBtn.Clicked(gtx):
		a.deleteSavedProfile()
	case c.resumeBtn.Clicked(gtx):
		if n := a.profileNet(c.selected()); n != nil {
			n.ResumeRetry()
		}
	case c.disconnectBtn.Clicked(gtx):
		if n := a.profileNet(c.selected()); n != nil {
			a.disconnect(n)
		}
	}
	if a.modal(gtx, 640, 60, func(gtx layout.Context) layout.Dimensions {
		header := []layout.Widget{
			a.bold(17, a.col.Fg, "Connections").Layout,
			spacer(0, 10),
			a.chipRow,
			a.profileState,
			spacer(0, 4),
			a.tabRow,
			spacer(0, 6),
		}
		var items []layout.Widget
		if c.tr.tab == 1 {
			items = append(items, a.transportRows()...)
		} else {
			items = append(items,
				a.kindRow,
				spacer(0, 14),
				a.formRow("Name", a.field(&c.name, "Network name")),
				a.formRow(map[bool]string{false: "Host:port", true: "Relay URL"}[c.relay()], a.field(&c.addr, map[bool]string{false: "irc.libera.chat:6697", true: "wss://host:9001/api"}[c.relay()])),
				a.formRow("", a.check(&c.tls, "Enable TLS")),
				a.formRow("Nickname", a.field(&c.nick, "nickname")),
				a.formRow("Account username", a.field(&c.sasl, "SASL account (optional)")),
				a.formRow("Account password", a.field(&c.pass, passHint(c))),
				a.formRow("", a.check(&c.remember, "Save password in the "+a.storeName())),
				a.formRow("Autojoin", a.field(&c.channels, "#channel #other")),
				a.formRow("", a.check(&c.reconnect, "Reconnect after connection loss")),
			)
		}
		footer := []layout.Widget{
			func(gtx layout.Context) layout.Dimensions {
				if c.err == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Bottom: 10}.Layout(gtx, a.sans(13, a.col.ANSI[1], c.err).Layout)
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if c.sel < 0 {
							return layout.Dimensions{}
						}
						return a.button(&c.deleteBtn, "Delete profile", false)(gtx)
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						n := a.profileNet(c.selected())
						if n == nil || n.Phase() == session.PhaseOffline && !n.RetryPaused() {
							return layout.Dimensions{}
						}
						return layout.Flex{}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if !n.RetryPaused() {
									return layout.Dimensions{}
								}
								return layout.Inset{Right: 8}.Layout(gtx, a.button(&c.resumeBtn, "Resume retry", false))
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Right: 8}.Layout(gtx, a.button(&c.disconnectBtn, "Disconnect", false))
							}),
						)
					}),
					layout.Rigid(a.button(&c.cancelBtn, "Cancel", false)),
					layout.Rigid(spacer(8, 0)),
					layout.Rigid(a.button(&c.saveBtn, "Save", false)),
					layout.Rigid(spacer(8, 0)),
					layout.Rigid(a.button(&c.connectBtn, "Save & connect", true)),
				)
			},
		}
		return a.headBodyFoot(gtx, header, items, footer, &c.scroll)
	}) {
		a.closeConnect()
	}
}

func passHint(c *connectDialog) string {
	if c.sel >= 0 && c.sel < len(c.saved) && c.saved[c.sel].RememberPassword {
		return "saved · leave blank to reuse"
	}
	return "optional"
}

// kindRow picks the connection type.
func (a *App) kindRow(gtx layout.Context) layout.Dimensions {
	c := &a.connect
	children := make([]layout.FlexChild, len(connKinds))
	for i, k := range connKinds {
		i, k := i, k
		children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if c.kindChips[i].Clicked(gtx) {
				c.kind = i
			}
			return layout.Inset{Right: 8, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return c.kindChips[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					bg, fg := a.col.Panel, a.col.Muted
					if c.kind == i {
						bg, fg = a.col.Selection, a.col.Accent
					}
					return background(gtx, bg, 12, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 10, Right: 10, Top: 3, Bottom: 3}.Layout(gtx, a.sans(12, fg, k.label).Layout)
					})
				})
			})
		})
	}
	return layout.Flex{}.Layout(gtx, children...)
}

// chipRow lists saved connections as selectable chips, wrapping to more lines.
func (a *App) chipRow(gtx layout.Context) layout.Dimensions {
	c := &a.connect
	chip := func(btn *widget.Clickable, label string, active bool) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: 8, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					bg, fg := a.col.Panel, a.col.Fg
					if active {
						bg, fg = a.col.Selection, a.col.Accent
					}
					return background(gtx, bg, 14, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 12, Right: 12, Top: 5, Bottom: 5}.Layout(gtx, a.sans(13, fg, label).Layout)
					})
				})
			})
		}
	}
	items := []layout.Widget{chip(&c.newChip, "+ New connection", c.sel < 0)}
	for i, p := range c.saved {
		ph := a.profilePhase(p)
		items = append(items, chip(&c.chips[i], dotted(ph)+p.Name+" · "+strings.ToLower(ph.String()), c.sel == i))
	}
	return flow(gtx, items)
}

// dotted prefixes a profile name with a glyph for its state.
func dotted(p session.Phase) string {
	if p == session.PhaseOffline {
		return "○ "
	}
	return "● "
}

// selected is the saved profile the dialog edits, or the zero Profile.
func (c *connectDialog) selected() core.Profile {
	if c.sel >= 0 && c.sel < len(c.saved) {
		return c.saved[c.sel]
	}
	return core.Profile{}
}

// profileNet finds the live network of a saved profile.
func (a *App) profileNet(p core.Profile) *network {
	if p.ID == "" {
		return nil
	}
	return a.netOf(a.mgr.Network(p.ID))
}

func (a *App) profilePhase(p core.Profile) session.Phase {
	if n := a.profileNet(p); n != nil {
		return n.Phase()
	}
	return session.PhaseOffline
}

// profileState says in words where the selected profile stands, so it is clear
// why a saved network is, or is not, in the sidebar.
func (a *App) profileState(gtx layout.Context) layout.Dimensions {
	c := &a.connect
	p := c.selected()
	if p.ID == "" {
		return layout.Dimensions{}
	}
	text, ph := "Offline · not in the sidebar. Connect to bring it back.", a.profilePhase(p)
	if n := a.profileNet(p); n != nil && n.RetryPaused() {
		text = n.Status + " · still in the sidebar. Resume retry, or Connect."
	} else if n != nil && ph != session.PhaseOffline {
		text = ph.String() + " · " + strings.TrimPrefix(n.Status, ph.String()+" · ")
	} else if n != nil && n.Status != "" && n.Status != "Offline" {
		text = n.Status + " · not in the sidebar"
	}
	return layout.Inset{Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				size := gtx.Dp(8)
				fillRound(gtx, a.phaseColor(ph), image.Pt(size, size), size/2)
				return layout.Dimensions{Size: image.Pt(size, size)}
			}),
			layout.Rigid(spacer(8, 0)),
			layout.Flexed(1, a.sans(12, a.col.Muted, text).Layout),
		)
	})
}
