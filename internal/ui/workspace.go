package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/credentials"
	"strings"
)

type networkTab struct {
	view *view
	item *container.TabItem
}
type workspace struct {
	catchUp              catchSettings
	review               *reviewPane
	scripting            scriptState
	keychain             credentials.Store
	vault                *credentials.Vault
	resolvingCredentials bool
	profileRepository    *core.Repository
	dismissed            map[string]bool
	startDiscovered      func(*view, connectionProfile, string)
	adaptive             *adaptiveState
	wallpaperCancel      context.CancelFunc
	closed               bool
	unified              bool
	flatNetworks         bool   // list a connection's networks beside it, not under it
	pane                 string // Global pane covering the active transcript.
	scriptsRow           bool   // show a Scripts row in the network list
	mentionsRow          bool   // show a Mentions row at the top of the network list
	collapsed            map[string]bool
	syncing, switching   bool
	app                  fyne.App
	w                    fyne.Window
	tabs                 *container.AppTabs
	networks             []*networkTab
	active               *networkTab
	add                  *container.TabItem
}

func newWorkspace(a fyne.App) *workspace {
	first := newView(a)
	s := &workspace{app: a, w: first.w, unified: a.Preferences().BoolWithFallback("unifiedSidebar", true), flatNetworks: a.Preferences().Bool("flatNetworkList"), mentionsRow: a.Preferences().BoolWithFallback("mentionsInList", true), scriptsRow: a.Preferences().BoolWithFallback("scriptsInList", true), collapsed: map[string]bool{}, adaptive: &adaptiveState{}}
	if cfg, err := core.LoadConfig(); err == nil {
		s.loadCatchUp(cfg.Theme)
	}
	_ = json.Unmarshal([]byte(a.Preferences().String("collapsedNetworks")), &s.collapsed)
	if s.collapsed == nil {
		s.collapsed = map[string]bool{}
	}
	s.tabs = container.NewAppTabs()
	s.add = container.NewTabItem("+", container.NewWithoutLayout())
	s.attach(first)
	s.w.Canvas().AddShortcut(&fyne.ShortcutCopy{}, func(fyne.Shortcut) { s.copySelectedRows() })
	s.tabs.OnSelected = func(item *container.TabItem) {
		if s.syncing {
			return
		}
		if item == s.add {
			if s.active != nil {
				s.tabs.Select(s.active.item)
				s.active.view.showConnections(true)
			}
			return
		}
		for _, network := range s.networks {
			if network.item == item {
				s.activate(network.view)
				if network.view.transcriptVisible() && network.view.atBottom() && network.view.search.Text == "" {
					network.view.markRead(network.view.target)
				}
				return
			}
		}

	}
	if s.unified {
		s.w.SetContent(first.frame)
	} else {
		s.w.SetContent(s.tabs)
	}
	s.w.SetOnClosed(func() {
		s.closed = true
		s.stopScripts()
		if s.wallpaperCancel != nil {
			s.wallpaperCancel()
		}
		s.adaptive.sequence++
		for _, network := range s.networks {
			network.view.disconnect()
		}
	})
	s.activate(first)
	s.watchWallpaper()
	return s
}
func (s *workspace) attach(v *view) *networkTab {
	v.workspace = s
	label := "Connect"
	if v.profile.Name != "" {
		label = v.profile.Name
	}
	content := fyne.CanvasObject(v.frame)
	if s.unified {
		content = container.NewWithoutLayout()
	}
	network := &networkTab{view: v, item: container.NewTabItem(label, content)}
	s.networks = append(s.networks, network)
	if s.add != nil && len(s.tabs.Items) > 0 {
		s.tabs.Remove(s.add)
	}
	s.tabs.Append(network.item)
	if s.add != nil {
		s.tabs.Append(s.add)
	}
	s.active = network
	s.refreshScriptStatus()
	return network
}
func (s *workspace) connect(p connectionProfile, password string, source *view) {
	for id := range s.dismissed {
		if id == p.ID || strings.HasPrefix(id, p.ID+"/") {
			delete(s.dismissed, id)
		}
	}
	for _, network := range s.networks {
		if network.view.profile.ID == p.ID && p.ID != "" {
			s.tabs.Select(network.item)
			v := network.view
			live := v.ready || (v.sessionContext != nil && v.sessionContext.Err() == nil)
			unchanged := v.profile.Address == p.Address && v.profile.Nick == p.Nick && v.profile.SASLUser == p.SASLUser && v.profile.Bouncer == p.Bouncer && v.profile.NetworkID == p.NetworkID && v.sessionPassword == password && sameTransport(v.profile, p)
			if !live || !unchanged {
				v.startProfileHere(p, password)
			} else {
				v.profile = p
			}
			s.refreshTab(v)
			return
		}
	}
	v := source
	var network *networkTab
	if v.profile.ID != "" {
		v = makeView(s.app, s.w)
		network = s.attach(v)
	} else {
		for _, n := range s.networks {
			if n.view == v {
				network = n
				break
			}
		}
	}
	v.startProfileHere(p, password)
	if network != nil {
		s.activate(network.view)
	}
	s.refreshTab(v)
}
func (s *workspace) refreshTab(v *view) {
	defer s.refreshTree()
	s.updateTabLabels()
	for _, n := range s.networks {
		n.view.refreshConnectionBanner()
	}
}

// tabLabel builds a tab title: name, an offline note, and on tabs you aren't
// viewing a highlight count, or a dot when it's only unread. Tabs only show
// with the unified sidebar off.
func (s *workspace) tabLabel(v *view) string {
	label := v.profile.Name
	if label == "" {
		label = "Connect"
	}
	if v.profile.ID != "" && !v.ready {
		label += " · " + v.connectionLabel()
	}
	if s.unified || v.counts == nil || (s.active != nil && s.active.view == v) {
		return label
	}
	unread, highlights := 0, 0
	for _, ch := range v.channels {
		unread += v.counts.Unread(ch)
		highlights += v.counts.Highlights(ch)
	}
	switch {
	case highlights > 0:
		label += fmt.Sprintf(" · %d!", highlights)
	case unread > 0:
		label += " •"
	}
	return label
}

// updateTabLabels refreshes all titles and repaints once if any changed.
func (s *workspace) updateTabLabels() {
	changed := false
	for _, network := range s.networks {
		if label := s.tabLabel(network.view); network.item.Text != label {
			network.item.Text = label
			changed = true
		}
	}
	if changed {
		s.tabs.Refresh()
	}
}

func (v *view) isForegroundView() bool {
	return v.workspace == nil || (!v.workspace.switching && v.workspace.active != nil && v.workspace.active.view == v)
}

func (v *view) transcriptVisible() bool {
	return v.isForegroundView() && (v.workspace == nil || !v.workspace.paneShowing(v))
}

func (s *workspace) activate(v *view) {
	if s.review != nil && s.review.host != v {
		s.closePane()
	}
	if !s.switching && s.active != nil && s.active.view == v && v.viewMenu != nil && s.w.MainMenu() == v.viewMenu {
		if (s.unified && s.w.Content() == v.frame) || (!s.unified && s.w.Content() == s.tabs && s.tabs.Selected() == s.active.item) {
			s.w.Canvas().Focus(v.input)
			return
		}
	}
	s.switching = true
	for _, n := range s.networks {
		if n.view == v {
			s.active = n
			break
		}
	}
	if s.unified {
		if s.w.Content() != v.frame {
			s.w.SetContent(v.frame)
		}
	} else {
		if s.w.Content() != s.tabs {
			s.w.SetContent(s.tabs)
		}
		for _, n := range s.networks {
			if n.view == v && s.tabs.Selected() != n.item {
				s.tabs.Select(n.item)
				break
			}
		}
	}
	v.installShortcuts()
	if !s.unified {
		s.syncing = true
		v.sidebar.UnselectAll()
		v.sidebar.Refresh()
		for i, ch := range v.visibleBuffers() {
			if ch == v.target {
				v.sidebar.Select(i)
				break
			}
		}
		s.syncing = false
	}
	if s.unified {
		v.frame.Resize(s.w.Canvas().Size())
	}
	v.layoutPanels()
	s.switching = false
	s.updateTabLabels()
	s.refreshTree()
	s.w.Canvas().Focus(v.input)
}
