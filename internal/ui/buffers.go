package ui

import (
	"encoding/json"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	"github.com/rnocx/irkki/internal/core"
	"strings"
)

type bufferState struct {
	Order  []string
	Hidden map[string]bool
	Closed map[string]bool
}

func (v *view) visibleBuffers() []string {
	out := []string{}
	owned := v.relayOwned()
	for _, ch := range v.channels {
		if !v.hidden[ch] && (owned == nil || owned[ch]) {
			out = append(out, ch)
		}
	}
	return out
}

// relayOwned is what a WeeChat or Injected window is allowed to list: the
// status row plus buffers the relay bound to it. Nil for other windows. Saved
// layout can name buffers from another network, or ones that are gone, and
// those ended up under the wrong row where you couldn't write to or close
// them. A buffer isn't listed until the relay has bound it.
func (v *view) relayOwned() map[string]bool {
	if !v.isRelay() {
		return nil
	}
	owner := v
	if v.relayOwner != nil {
		owner = v.relayOwner
	}
	set := map[string]bool{"Server": true}
	if owner.relayState != nil {
		for _, binding := range owner.relayState.bindings {
			if binding.view == v {
				set[binding.target] = true
			}
		}
	}
	return set
}
func (v *view) saveBufferState() {
	if v.profile.ID == "" {
		return
	}
	data, _ := json.Marshal(bufferState{Order: v.bufferOrder(), Hidden: v.hidden, Closed: v.closedBuffers})
	v.app.Preferences().SetString("buffers:"+v.profile.ID, string(data))
	v.flushSharedSettings()
}
func (v *view) loadBufferState() {
	if v.profile.ID == "" {
		return
	}
	var saved bufferState
	raw := v.app.Preferences().String("buffers:" + v.profile.ID)
	if raw == "" && v.legacyChildID() != "" {
		raw = v.app.Preferences().String("buffers:" + v.legacyChildID())
	}
	fromPrefs := json.Unmarshal([]byte(raw), &saved) == nil
	// The shared profile file is shared with the terminal frontend and wins when
	// it holds layout; preferences remain the fallback for embedded use.
	if shared, ok := v.sharedSettings(); ok {
		// Muted and quiet buffers load whether or not a layout is saved yet.
		v.profile.MutedBuffers, v.profile.QuietBuffers = shared.Muted, shared.Quiet
	}
	if shared, ok := v.sharedSettings(); ok && (len(shared.Order) > 0 || len(shared.Closed) > 0 || len(shared.Hidden) > 0) {
		saved = bufferState{Order: shared.Order, Hidden: shared.Hidden, Closed: shared.Closed}
	} else if !fromPrefs {
		return
	}
	v.closedBuffers = saved.Closed
	v.channels = []string{"Server"}
	v.hidden = map[string]bool{}
	for _, ch := range saved.Order {
		if ch != "Server" && ch != "" && !v.closedBuffers.Has(v.roster, ch) && !strings.ContainsAny(ch, " \r\n\x00:") {
			exists := false
			for _, old := range v.channels {
				if v.roster.Same(ch, old) {
					exists = true
				}
			}
			if !exists {
				v.channels = append(v.channels, ch)
				v.hidden[ch] = saved.Hidden[ch]
			}
		}
	}
}

// sharedKey is where this view's layout and read state live in the shared
// profile file: the profile itself, or a bouncer child under its parent.
func (v *view) sharedKey() (profileID, networkID string) {
	// Relay networks have no network ID. Keyed by the parent alone they'd
	// overwrite the connection's own layout.
	if v.profile.ParentID != "" && v.profile.NetworkID == "" && strings.HasPrefix(v.profile.ID, v.profile.ParentID+"/relay/") {
		return v.profile.ParentID, "relay:" + strings.TrimPrefix(v.profile.ID, v.profile.ParentID+"/relay/")
	}
	if v.profile.ParentID != "" {
		return v.profile.ParentID, v.profile.NetworkID
	}
	return v.profile.ID, ""
}
func (v *view) sharedRepository() *core.Repository {
	if v.workspace == nil || v.profile.ID == "" {
		return nil
	}
	return v.workspace.profileRepository
}
func (v *view) sharedSettings() (core.BufferSettings, bool) {
	repo := v.sharedRepository()
	if repo == nil {
		return core.BufferSettings{}, false
	}
	id, network := v.sharedKey()
	return repo.LoadBufferSettings(id, network)
}

// flushSharedSettings writes buffer order, hidden/closed buffers and read
// markers to the shared profile file. Read markers only advance there.
func (v *view) flushSharedSettings() {
	repo := v.sharedRepository()
	if repo == nil {
		return
	}
	id, network := v.sharedKey()
	settings := core.BufferSettings{Order: v.bufferOrder(), Closed: v.closedBuffers, Hidden: v.hidden, Read: v.timeline.readTimes, Muted: v.profile.MutedBuffers, Quiet: v.profile.QuietBuffers}
	if err := repo.SaveBufferSettings(id, network, settings); err != nil {
		v.append("Server", "Layout and read positions were not shared with other frontends: "+err.Error())
	}
}

func (v *view) refreshBufferList() {
	if v.workspace != nil && v.workspace.unified {
		visible := false
		for _, ch := range v.visibleBuffers() {
			if ch == v.target {
				visible = true
			}
		}
		if !visible {
			v.selectBuffer("Server")
		} else {
			v.selectBuffer(v.target)
		}
		if v.bufferManager != nil {
			v.bufferManager.Refresh()
		}
		v.workspace.refreshTree()
		return
	}
	v.sidebar.UnselectAll()
	v.sidebar.Refresh()
	if v.bufferManager != nil {
		v.bufferManager.Refresh()
	}
	visible := v.visibleBuffers()
	for i, ch := range visible {
		if ch == v.target {
			v.sidebar.Select(i)
			return
		}
	}
	v.sidebar.Select(0)
}
func (v *view) hideBuffer(ch string) {
	ch = v.canonical(ch)
	v.forgetCachedBuffer(ch)
	if ch == "Server" {
		return
	}
	v.drafts[v.target] = v.input.Text
	v.hidden[ch] = true
	v.saveBufferState()
	v.refreshBufferList()
}
func (v *view) moveBuffer(ch string, delta int) {
	for i, old := range v.channels {
		if old == ch && i > 0 {
			v.channels = core.MoveTo(v.channels, ch, i+delta+1, 1, v.roster.Same)
			v.saveBufferState()
			v.refreshBufferList()
			return
		}
	}
}
func (v *view) closeLocalBuffer(ch string) {
	v.forgetCachedBuffer(v.canonical(ch))
	v.monitorPrivate(ch, false)
	ch = v.canonical(ch)
	if ch == "Server" {
		return
	}
	v.closedBuffers = v.closedBuffers.Close(v.roster, ch)
	key := v.roster.Fold(ch)
	delete(v.timeline.pending, key)
	delete(v.timeline.initialized, key)
	delete(v.timeline.exhausted, key)
	delete(v.topics, ch)
	delete(v.lastRead, ch)
	out := []string{}
	for _, old := range v.channels {
		if old != ch {
			out = append(out, old)
		}
	}
	v.channels = out
	delete(v.hidden, ch)
	delete(v.closing, ch)
	delete(v.history, ch)
	delete(v.drafts, ch)
	if v.target == ch {
		v.target = "Server"
		v.input.setTextAtEnd(v.drafts["Server"])
	}
	v.counts.Clear(ch)
	delete(v.inputHistory, ch)
	v.updateMentionButton()
	v.saveBufferState()
	v.refreshBufferList()
}
func (v *view) closeBuffer(ch string) {
	ch = v.canonical(ch)
	if ch == "Server" {
		if !v.ready && v.workspace != nil {
			v.workspace.closeNetwork(v)
		}
		return
	}
	if !v.ready || v.client == nil {
		v.closeLocalBuffer(ch)
		return
	}
	if client, ok := v.client.(*relayCommands); ok {
		v.perform(func(chatClient) error { return client.input(ch, "/buffer close") }, nil)
		return
	}
	if v.roster.Has(ch) && v.client != nil && v.ready {
		if v.closing[ch] {
			return
		}
		v.closing[ch] = true
		c, gen := v.client, v.generation
		go func() {
			err := c.Part(ch, "Closing buffer")
			if err != nil {
				fyne.Do(func() {
					if gen == v.generation {
						delete(v.closing, ch)
						dialog.ShowError(err, v.w)
					}
				})
			}
		}()
		return
	}

	v.closeLocalBuffer(ch)
}
func (v *view) bufferMenu(ch string, pos fyne.Position) {
	if ch == "Server" {
		items := []*fyne.MenuItem{fyne.NewMenuItem("Manage buffers", v.manageBuffers)}
		if !v.ready && v.workspace != nil {
			items = append(items, fyne.NewMenuItem("Close network", func() { v.workspace.closeNetwork(v) }))
		} else if v.ready {
			items = append(items, fyne.NewMenuItem("Disconnect", v.disconnect))
		}
		widget.ShowPopUpMenuAtPosition(fyne.NewMenu("Network", items...), v.w.Canvas(), pos)
		return
	}
	widget.ShowPopUpMenuAtPosition(fyne.NewMenu(ch,
		fyne.NewMenuItem("Move up", func() { v.moveBuffer(ch, -1) }),
		fyne.NewMenuItem("Move down", func() { v.moveBuffer(ch, 1) }),
		fyne.NewMenuItemSeparator(),
		v.flagMenuItem(ch, "Mute", core.FlagMute),
		v.flagMenuItem(ch, "Hide join/part/quit lines", core.FlagHideEvents),
		fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem("Hide (stay joined)", func() { v.hideBuffer(ch) }),
		fyne.NewMenuItem("Close buffer", func() { v.closeBuffer(ch) })), v.w.Canvas(), pos)
}

// flagMenuItem is a checkable menu entry for a per-buffer setting.
func (v *view) flagMenuItem(ch, label, flag string) *fyne.MenuItem {
	on := v.profile.BufferFlag(v.roster, ch, flag)
	item := fyne.NewMenuItem(label, func() { v.setBufferFlag(ch, flag, !on) })
	item.Checked = on
	return item
}

type bufferRow struct {
	widget.Label
	view   *view
	buffer string
}

func (r *bufferRow) TappedSecondary(e *fyne.PointEvent) {
	r.view.bufferMenu(r.buffer, e.AbsolutePosition)
}
func (v *view) manageBuffers() {
	chosen := ""
	list := widget.NewList(func() int { return len(v.channels) }, func() fyne.CanvasObject { return widget.NewLabel("") }, func(i widget.ListItemID, o fyne.CanvasObject) {
		if i >= len(v.channels) {
			return
		}
		label := v.channels[i]
		if v.hidden[label] {
			label += " [hidden]"
		}
		o.(*widget.Label).SetText(label)
	})
	v.bufferManager = list
	list.OnSelected = func(i widget.ListItemID) {
		if i < len(v.channels) {
			chosen = v.channels[i]
		}
	}
	action := func(fn func(string)) {
		if chosen != "" {
			fn(chosen)
			chosen = ""
			list.UnselectAll()
			list.Refresh()
		}
	}
	buttons := container.NewHBox(flatButton("[up]", func() { action(func(ch string) { v.moveBuffer(ch, -1) }) }), flatButton("[down]", func() { action(func(ch string) { v.moveBuffer(ch, 1) }) }), flatButton("[show]", func() {
		action(func(ch string) { delete(v.hidden, ch); v.saveBufferState(); v.refreshBufferList(); v.jumpBuffer(ch) })
	}), flatButton("[hide]", func() { action(v.hideBuffer) }), flatButton("[close]", func() { action(v.closeBuffer) }))
	popup := dialog.NewCustom("Buffers · order is saved", "Done", container.NewBorder(nil, buttons, nil, nil, list), v.w)
	popup.SetOnClosed(func() {
		if v.bufferManager == list {
			v.bufferManager = nil
		}
	})
	popup.Resize(fyne.NewSize(520, 360))
	popup.Show()
}

// Only user actions clear a persisted close; bouncer replay must not do so.
func (v *view) reopenClosedBuffer(target string) {
	if v.closedBuffers.Reopen(v.roster, target) {
		v.saveBufferState()
		v.rebindParked(target)
	}
}
