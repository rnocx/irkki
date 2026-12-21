package ui

import (
	"fmt"
	"strings"
)

func isChannel(s string) bool { return strings.HasPrefix(s, "#") || strings.HasPrefix(s, "&") }
func (v *view) channelHeader() bool {
	return isChannel(v.target) && (v.workspace == nil || !v.workspace.paneShowing(v))
}
func (v *view) layoutPanels() {
	p := v.app.Preferences()
	if p.Bool("buffersCollapsed") != v.buffersCollapsed {
		p.SetBool("buffersCollapsed", v.buffersCollapsed)
	}
	if p.BoolWithFallback("nicksCollapsed", true) != v.nicksCollapsed {
		p.SetBool("nicksCollapsed", v.nicksCollapsed)
	}
	if !v.buffersCollapsed {
		v.bufferPanel.Show()
		v.bufferDivider.Show()
	} else {
		v.bufferPanel.Hide()
		v.bufferDivider.Hide()
	}
	if v.channelHeader() {
		label := fmt.Sprintf("Members · %d", len(v.members))
		if !v.nicksCollapsed {
			label = fmt.Sprintf("Hide members · %d", len(v.members))
		}
		v.memberButton.SetText(label)
		v.memberButton.Show()
		v.eventControls.Show()
		if v.hasGroups {
			v.allEvents.Show()
		}
	} else {
		v.memberButton.Hide()
		v.eventControls.Hide()
		v.allEvents.Hide()
	}
	if !v.nicksCollapsed && v.channelHeader() {
		v.nickPanel.Show()
		v.nickDivider.Show()
	} else {
		v.nickPanel.Hide()
		v.nickDivider.Hide()
	}
	v.heading.Refresh()
	v.refreshViewMenu()

	v.frame.Refresh()
}
func (v *view) refreshMembers() {
	v.members = v.roster.Members(v.target)
	v.nickRows = groupedNickRows(v.members, v.groupNicks)
	v.memberTitle.Text = fmt.Sprintf("Members · %d", len(v.members))
	v.memberTitle.Refresh()
	if v.recovery.Active {
		v.memberHint.SetText("Offline")
		v.memberHint.Show()
	} else if v.roster.Loading(v.target) {
		v.memberHint.SetText("Loading members…")
		v.memberHint.Show()
	} else if !v.roster.Has(v.target) {
		v.memberHint.SetText("Not in this channel")
		v.memberHint.Show()
	} else {
		v.memberHint.Hide()
	}
	for i, row := range v.nickRows {
		height := activeFontSize + 5
		if row.Header != "" {
			height += 2
		}
		v.memberList.SetItemHeight(i, height)
	}
	v.memberList.Refresh()
	v.layoutPanels()
}
