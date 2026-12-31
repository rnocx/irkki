package tui

import (
	"cmp"
	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
	"slices"
	"strconv"
)

type bufferGroup struct {
	network *network
	id      string
}

const (
	glyphOpen   = "▾"
	glyphClosed = "▸"
)

// rowLabel puts the collapse glyph first on a network or server row.
func rowLabel(open bool, text string) string {
	if open {
		return glyphOpen + " " + text
	}
	return glyphClosed + " " + text
}

// statusBuffer is the buffer opened by clicking a server group's name: the
// network's own status window (Injected's @status).
func (g bufferGroup) statusBuffer() string {
	// A guest keeps what it was shown while the link is down.
	for _, known := range []map[string]relay.Buffer{g.network.metadata, g.network.shown} {
		for name, meta := range known {
			id := meta.Local["server_id"]
			if id == "" {
				id = meta.Local["server"]
			}
			if id == g.id && meta.Local["type"] == "server" {
				return name
			}
		}
	}
	return ""
}

// grouped reports whether this backend describes buffers per IRC network
// (Injected and the WeeChat relay both do), so they can be shown as one
// collapsible row per network with short names instead of one flat list of
// raw buffer names like irc.libera.#weechat.
func (n *network) grouped() bool {
	return n.profile.Backend == "irkki" || core.IsInjectedBackend(n.profile.Backend) || n.profile.Backend == "weechat"
}

// serverOf is the IRC network a relay buffer belongs to ("" for core buffers).
func serverOf(b relay.Buffer) string {
	if b.Local["plugin"] != "" && b.Local["plugin"] != "irc" {
		return ""
	}
	if id := b.Local["server_id"]; id != "" {
		return id
	}
	return b.Local["server"]
}

// described is a buffer's display data. A guest remembers it while
// reconnecting, so the internal name never shows.
func (n *network) described(name string) (relay.Buffer, bool) {
	b, ok := n.metadata[name]
	if !ok {
		b, ok = n.shown[name]
	}
	return b, ok
}

func (n *network) bufferLabel(name string) string {
	if b, ok := n.described(name); ok && n.grouped() {
		if b.Local["type"] == "server" && b.Local["host"] == "" {
			return "Server"
		}
		if label := b.Local["channel"]; label != "" {
			return label
		}
		if b.ShortName != "" {
			return b.ShortName
		}
	}
	return name
}
func (n *network) bufferPath(name string) string {
	// The host's window is a group of its own, so its name alone places it.
	if b, ok := n.described(name); ok && n.grouped() && serverOf(b) != "" && b.Local["host"] == "" {
		return b.Local["server"] + " / " + n.bufferLabel(name)
	}
	if n.isHostWindow(name) {
		return n.bufferLabel(name)
	}
	return name
}

// badgeShown reports whether a buffer's unread count is visible: server
// buffers never show one, and neither does the buffer being read right now.
func (a *app) badgeShown(n *network, b *core.Buffer) bool {
	if n.hides(b.Name) {
		return false
	}
	unread, _ := a.badgeCounts(n, b)
	// The host's Irkki window is the exception: it shows that an answer came.
	meta, _ := n.described(b.Name)
	server := meta.Local["type"] == "server" && !n.isHostWindow(b.Name)
	return b.Name != "Server" && !server && unread > 0 && (a.selected.n != n || a.selected.name != b.Name || a.view(a.selected).Hold)
}

// badgeCounts is what a buffer's badge counts. A muted buffer counts only its
// mentions: plain traffic stays quiet, but being addressed still shows.
func (a *app) badgeCounts(n *network, b *core.Buffer) (unread, highlights int) {
	if n.profile.BufferFlag(n.state.Roster, b.Name, core.FlagMute) {
		return b.Highlights, b.Highlights
	}
	return b.Unread, b.Highlights
}

// badge formats " (3) !" for counts; empty when nothing is unread.
func badge(unread, highlights int) string {
	if unread <= 0 {
		return ""
	}
	s := " (" + strconv.Itoa(unread) + ")"
	if highlights > 0 {
		s += " !"
	}
	return s
}
func (a *app) bufferNode(n *network, b *core.Buffer) *tview.TreeNode {
	label := tview.Escape(clean(n.bufferLabel(b.Name)))
	if n.profile.BufferFlag(n.state.Roster, b.Name, core.FlagMute) {
		label += " · muted"
	}
	if core.IsWeeChatBackend(n.profile.Backend) {
		switch n.metadata[b.Name].Notify {
		case "none":
			label += " · WC muted"
		case "highlight":
			label += " · WC @"
		case "message":
			label += " · WC messages"
		}
	}
	if a.classic() {
		label = "  " + label
	}
	flagged := 0
	if a.badgeShown(n, b) {
		unread, highlights := a.badgeCounts(n, b)
		if !a.classic() {
			label += badge(unread, highlights)
		}
		flagged = highlights
	}
	return a.flagNode(a.styleNode(tview.NewTreeNode(label).SetReference(selection{n, b.Name})), flagged)
}

// networkUnread sums the visible badges of a network, so a collapsed network
// or server group still shows that something happened inside it.
func (a *app) networkUnread(n *network) (unread, highlights int) {
	for _, b := range n.state.Buffers {
		if n.skipWeeChatBuffer(b.Name) {
			continue
		}
		if a.badgeShown(n, b) {
			u, h := a.badgeCounts(n, b)
			unread += u
			highlights += h
		}
	}
	return
}

// promotable reports whether a remote's rows can stand without its own: there
// are some, and each is a network or the host's window.
func promotable(n *network, node *tview.TreeNode) bool {
	for _, child := range node.GetChildren() {
		switch ref := child.GetReference().(type) {
		case bufferGroup:
		case selection:
			if !n.isHostWindow(ref.name) {
				return false
			}
		}
	}
	return len(node.GetChildren()) > 0
}

func (a *app) networkBuffers(n *network, node *tview.TreeNode, expanded map[any]bool) {
	groups := map[string]*tview.TreeNode{}
	groupText := map[string]string{}
	groupCount := map[string][2]int{}
	for _, b := range n.sidebarBuffers() {
		if n.skipWeeChatBuffer(b.Name) {
			continue
		}
		meta, known := n.described(b.Name)
		// The network row itself opens the status window, so it has no child row.
		if b.Name == "Server" {
			continue
		}
		// The host's window is a buffer of its own, with its own unread count.
		if n.isHostWindow(b.Name) {
			node.AddChild(a.bufferNode(n, b))
			continue
		}
		if n.grouped() && meta.Local["type"] == "server" && serverOf(meta) != "" {
			a.groupNode(n, meta, groups, groupText, expanded, node)
			continue
		}
		if !n.grouped() || !known || serverOf(meta) == "" {
			node.AddChild(a.bufferNode(n, b))
			continue
		}
		id := meta.Local["server_id"]
		if id == "" {
			id = meta.Local["server"]
		}
		parent := a.groupNode(n, meta, groups, groupText, expanded, node)
		parent.AddChild(a.bufferNode(n, b))
		if a.badgeShown(n, b) && !a.classic() {
			c := groupCount[id]
			u, h := a.badgeCounts(n, b)
			groupCount[id] = [2]int{c[0] + u, c[1] + h}
			parent.SetText(rowLabel(parent.IsExpanded(), groupText[id]) + badge(groupCount[id][0], groupCount[id][1]))
			a.flagNode(parent, groupCount[id][1])
		}
	}
}

// Metadata is display-only; routing, drafts and read positions retain their
// unique backend buffer names so identically named channels never mix.
func (n *network) rememberMetadata(b relay.Buffer) {
	if n.metadata == nil {
		n.metadata = map[string]relay.Buffer{}
	}
	if b.Local != nil || core.IsWeeChatBackend(n.profile.Backend) {
		b.Lines = nil
		b.Root = relay.Group{}
		n.metadata[b.Name] = b
		if n.profile.Backend == "irkki" {
			if n.shown == nil {
				n.shown = map[string]relay.Buffer{}
			}
			n.shown[b.Name] = b
		}
	}
}
func (n *network) displayName() string {
	return n.profile.Name
}

// hidesUmbrella reports whether a bouncer account connection should be left out of
// the buffer list. Once it is connected and its networks are listed, the
// account entry only repeats them (BouncerServ is reachable from any network).
// It stays visible while disconnected, while it has no networks, and while it
// is the selected buffer, so status and errors are never hidden.
func (a *app) hidesUmbrella(n *network) bool {
	if n.profile.Bouncer == "" || n.profile.NetworkID != "" || n.profile.ParentID != "" || n.status != "connected" || a.selected.n == n {
		return false
	}
	for _, child := range a.networks {
		if child.profile.ParentID == n.profile.ID && n.profile.ID != "" {
			return true
		}
	}
	return false
}

// groupNode returns (creating on first use) the row for one network of an
// Injected account.
func (a *app) groupNode(n *network, meta relay.Buffer, groups map[string]*tview.TreeNode, groupText map[string]string, expanded map[any]bool, parentNode *tview.TreeNode) *tview.TreeNode {
	id := meta.Local["server_id"]
	if id == "" {
		id = meta.Local["server"]
	}
	if node := groups[id]; node != nil {
		return node
	}
	name := meta.Local["server"]
	if name == "" {
		name = id
	}
	ref := bufferGroup{n, id}
	if a.flat(n) && n.status != "connected" {
		name += " · offline"
	}
	groupText[id] = tview.Escape(clean(name))
	open, ok := expanded[ref]
	if !ok {
		open = true
	}
	node := a.styleNode(tview.NewTreeNode(rowLabel(open, groupText[id])).SetReference(ref))
	if a.classic() {
		// The classic list is flat, so a network row has to look different from
		// the channels below it.
		node.SetTextStyle(a.networkStyle(false)).SetSelectedTextStyle(a.networkStyle(true))
	}
	node.SetExpanded(open)
	groups[id] = node
	parentNode.AddChild(node)
	return node
}

func (a *app) relayWords(n *network) []string {
	if n.profile.WeeChat.RemoteKeywords && core.IsWeeChatBackend(n.profile.Backend) {
		return nil
	}
	return a.visual.HighlightKeywords
}

func (n *network) weeChatTranscript(b *core.Buffer) *core.Buffer {
	num := n.metadata[b.Name].Number
	if num <= 0 || n.profile.WeeChat.SeparateBuffers || !core.IsWeeChatBackend(n.profile.Backend) {
		return b
	}
	var parts []core.TranscriptPart
	for _, src := range n.state.Buffers {
		meta := n.metadata[src.Name]
		if meta.Number == num && !n.closed.Has(n.state.Roster, src.Name) && !(n.profile.WeeChat.FollowHidden && meta.Hidden) {
			parts = append(parts, core.TranscriptPart{Label: src.Name, Buffer: src})
		}
	}
	for _, p := range parts {
		if p.Buffer != b {
			n.windows.Queue(n.remote[p.Label], relay.UnreadWindow)
		}
	}
	return n.merged.Merge(b, parts)
}

func (n *network) skipWeeChatBuffer(name string) bool {
	return core.IsWeeChatBackend(n.profile.Backend) && (n.closed.Has(n.state.Roster, name) || n.profile.WeeChat.FollowHidden && n.metadata[name].Hidden)
}

func (n *network) sidebarBuffers() []*core.Buffer {
	buffers := n.state.Buffers
	if n.hideHost {
		buffers = slices.DeleteFunc(slices.Clone(buffers), func(b *core.Buffer) bool { return n.hides(b.Name) })
	}
	if core.IsWeeChatBackend(n.profile.Backend) && n.profile.WeeChat.FollowOrder {
		buffers = slices.Clone(buffers)
		slices.SortStableFunc(buffers, func(a, b *core.Buffer) int { return cmp.Compare(n.metadata[a.Name].Number, n.metadata[b.Name].Number) })
	}
	return buffers
}
