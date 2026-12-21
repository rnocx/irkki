package ui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/scripthost"
)

func (v *view) suspendConnectionBuffers() {
	if !v.recovery.Active {
		if v.target != "Server" {
			v.resumeBuffer = v.target
			v.selectConnectionBuffer("Server")
		}
		for _, ch := range v.channels {
			if !slices.Contains(v.offlineChannels, ch) {
				v.offlineChannels = append(v.offlineChannels, ch)
			}
		}
		v.channels = []string{"Server"}
		v.topics = map[string]string{}
	}
	v.typing = nil
	v.typingSender.Stop()
	if v.typingTimer != nil {
		v.typingTimer.Stop()
		v.typingTimer = nil
	}
	v.refreshTyping()
	v.pendingEchoes = nil
	v.completion = nil
	v.completionRequest++
	v.completionBusy = false
	v.closing = map[string]bool{}
	v.refreshConnectionBuffers()
}

func (v *view) restoreConnectionBuffers() {
	if len(v.offlineChannels) == 0 && v.resumeBuffer == "" {
		return
	}
	order := v.bufferOrder()
	for _, ch := range v.offlineChannels {
		if !v.closedBuffers.Has(v.roster, ch) && !slices.Contains(v.channels, ch) {
			v.channels = append(v.channels, ch)
		}
	}
	v.channels = core.ApplyOrder(v.channels, order, v.roster.Fold)
	v.offlineChannels = nil
	resume := v.resumeBuffer
	if resume != "" && v.target == "Server" && slices.Contains(v.visibleBuffers(), resume) {
		v.resumeBuffer = ""
		v.selectConnectionBuffer(resume)
	} else if v.target != "Server" {
		v.resumeBuffer = ""
	}
	v.refreshConnectionBuffers()
	v.refreshConnectionBanner()
}

// Transport changes must not activate a background network or dismiss a global
// pane the user is reading on another network.
func (v *view) selectConnectionBuffer(target string) {
	v.drafts[v.target] = v.input.Text
	v.target = target
	v.input.setTextAtEnd(v.drafts[target])
	v.historyIndex = -1
	v.divider = 0
}

func (v *view) refreshConnectionBuffers() {
	v.sidebar.UnselectAll()
	v.sidebar.Refresh()
	if v.bufferManager != nil {
		v.bufferManager.Refresh()
	}
	if v.workspace != nil && v.workspace.active != nil {
		v.workspace.refreshTree()
	}
	v.render()
}

// bufferOrder includes conversations temporarily removed by a transport loss.
// Saving layout while offline must not turn that outage into a closed buffer.
func (v *view) bufferOrder() []string {
	order := append([]string{}, v.offlineChannels...)
	for _, ch := range v.channels {
		if !slices.Contains(order, ch) {
			order = append(order, ch)
		}
	}
	return order
}

func (v *view) setConnectionStatus(text string) {
	v.connectionStatus = text
	v.status.SetText(text)
	if v.workspace != nil {
		v.workspace.refreshTab(v)
	} else {
		v.refreshConnectionBanner()
	}
}

func (v *view) refreshConnectionBanner() {
	if v.connectionBanner == nil {
		return
	}
	views := []*view{v}
	if v.workspace != nil {
		views = []*view{}
		for _, n := range v.workspace.networks {
			views = append(views, n.view)
		}
	}
	online := 0
	for _, other := range views {
		if other.ready {
			online++
		}
	}
	if v.recovery.Active && v.canRetryNow() {
		v.recoveryAction.Show()
	} else {
		v.recoveryAction.Hide()
	}
	v.networkButton.SetText(fmt.Sprintf("%d/%d online", online, len(views)))
	lines := []string{}
	for _, other := range views {
		if other.ready && !other.recovery.Lost.IsZero() {
			lines = append(lines, scripthost.Clean(other.profile.Name+" · "+other.recoverySummary()))
			continue
		}
		if other.ready || other.connectionStatus == "" {
			continue
		}
		text := other.connectionStatus
		if other.profile.Name != "" && !strings.Contains(text, other.profile.Name) {
			text += " · " + other.profile.Name
		}
		if other.connectionError != "" {
			reason := []rune(other.connectionError)
			if len(reason) > 240 {
				reason = append(reason[:240], '…')
			}
			text += " · " + string(reason)
		}
		lines = append(lines, scripthost.Clean(text))
	}
	if len(lines) == 0 {
		v.connectionBanner.Hide()
		return
	}
	if len(lines) > 3 {
		lines = lines[:3]
	}
	v.connectionBanner.SetText(strings.Join(lines, "\n"))
	v.connectionBanner.Show()
}

func (v *view) connectionLabel() string {
	if v.ready {
		return ""
	}
	status := strings.ToLower(v.connectionStatus)
	switch {
	case strings.Contains(status, "reconnect in"), strings.HasPrefix(status, "reconnecting"):
		return "reconnecting"
	case strings.HasPrefix(status, "registering"):
		return "registering"
	case strings.HasPrefix(status, "connecting"):
		return "connecting"
	default:
		return "offline"
	}
}
