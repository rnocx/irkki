package session

import (
	"cmp"
	"slices"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/relay"
)

func (n *Network) WeeChatMetadata(target string) relay.Buffer {
	if c, ok := n.Client.(*relayClient); ok && core.IsWeeChatBackend(n.Profile.Backend) {
		b, _ := c.buffer(target)
		return b
	}
	return relay.Buffer{}
}
func (n *Network) weeChatOrder(names []string) []string {
	if n.Profile.WeeChat.FollowOrder && core.IsWeeChatBackend(n.Profile.Backend) {
		slices.SortStableFunc(names, func(a, b string) int { return cmp.Compare(n.WeeChatMetadata(a).Number, n.WeeChatMetadata(b).Number) })
	}
	return names
}
func (n *Network) WeeChatTranscript(b *core.Buffer) *core.Buffer {
	if n.relayS == nil || n.Profile.WeeChat.SeparateBuffers {
		return b
	}
	num := n.WeeChatMetadata(b.Name).Number
	if num <= 0 {
		return b
	}
	var parts []core.TranscriptPart
	for _, bd := range n.relayS.bindings {
		if bd.buffer.Number != num || bd.net.Closed.Has(bd.net.State.Roster, bd.target) || bd.net.IsHidden(bd.target) || n.Profile.WeeChat.FollowHidden && bd.buffer.Hidden {
			continue
		}
		for _, src := range bd.net.State.Buffers {
			if src.Name == bd.target {
				if bd.net != n || src != b {
					n.relayS.windows.Queue(bd.buffer.ID, relay.UnreadWindow)
				}
				parts = append(parts, core.TranscriptPart{Label: bd.buffer.Name, Buffer: src})
				break
			}
		}
	}
	return n.relayS.merged.Merge(b, parts)
}

func (n *Network) WeeChatServers() []string {
	if n.relayS == nil {
		return nil
	}
	var buffers []relay.Buffer
	for _, bd := range n.relayS.bindings {
		buffers = append(buffers, bd.buffer)
	}
	return relay.ServerNames(buffers)
}

func (n *Network) WeeChatHistoryPending() int {
	if n.relayS == nil {
		return 0
	}
	return n.relayS.windows.Pending()
}

func (n *Network) WeeChatClock() string {
	if n.relayS != nil && n.Profile.WeeChat.FollowClock {
		return n.relayS.clock
	}
	return ""
}

// RefreshWeeChatUnread delays the selection read until the relay has supplied
// the lines behind its badge. Called with the manager lock held.
func (n *Network) RefreshWeeChatUnread(target string, ready func()) bool {
	rs := n.relayS
	if rs == nil || !core.IsWeeChatBackend(n.Profile.Backend) {
		return false
	}
	id := n.WeeChatBufferID(target)
	b := n.State.Buffer(target)
	if id <= 0 {
		return false
	}
	rs.windows.Retry(id)
	if rs.windows.Queue(id, relay.SelectedWindow) {
		if ready != nil {
			if rs.windowReady == nil {
				rs.windowReady = map[relay.ID]func(){}
			}
			rs.windowReady[id] = ready
		}
		return true
	}
	if n.Profile.WeeChat.LocalReads {
		return false
	}
	if rs.loading[id] == b {
		return true
	}
	if !b.NeedsRelayLines() {
		delete(rs.loading, id)
		return false
	}
	if rs.loading == nil {
		rs.loading = make(map[relay.ID]*core.Buffer)
	}
	rs.loading[id] = b
	go func() {
		lines, err := relay.HotlistLines(rs.session, id)
		n.m.Update(func() {
			if rs.loading[id] != b {
				return
			}
			delete(rs.loading, id)
			bd := rs.bindings[id]
			if n.relayS != rs || bd == nil || bd.net != n || bd.target != target || n.WeeChatBufferID(target) != id || n.State.Buffer(target) != b {
				return
			}
			if err != nil {
				rs.loading[id] = nil // Block automatic read until the next selection retries.
				n.Notice(target, "Could not load unread WeeChat lines. Select this channel to retry. "+err.Error())
				return
			}
			if !b.MergeHotlistLines(lines, func(l relay.Line) core.Entry { return n.relayEntry(bd.buffer, l, true) }) {
				rs.loading[id] = nil
				n.Notice(target, "WeeChat reported activity but returned no visible lines.")
				return
			}
			if ready != nil {
				ready()
			}
			if n.m.isViewed(n, target) {
				n.MarkRead(target)
			}
		})
	}()
	return true
}
