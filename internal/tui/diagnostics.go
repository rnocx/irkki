package tui

import (
	"slices"
	"time"

	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/injected"
	"github.com/rnocx/irkki/internal/relay"
)

func (n *network) diagnosticSnapshot() core.NetworkSnapshot {
	online := n.status == "connected"
	channels := 0
	for _, b := range n.state.Buffers {
		if (selection{n, b.Name}).isChannel() && (!online || n.relay != nil || n.state.Roster.Has(b.Name)) {
			channels++
		}
	}
	snap := n.diagnostics.Snapshot(n.profile, n.irc, online, n.ownNick("Server"), channels)
	if desc := relay.Describe(n.relay); online && desc != "" {
		snap.Transport = desc
		snap.ApplyWeeChat(n.relay, n.state.Buffers, n.windows.Pending(), n.profile.WeeChat.LocalReads)
	}
	injected.ApplyDiagnostics(&snap, n.relay)
	return snap
}

func (a *app) showNetworkStatus(selected *network) { a.diagnosticPage(selected, 0) }

func (a *app) diagnosticPage(selected *network, page int) {
	if len(a.networks) == 0 {
		a.message("No networks")
		return
	}
	index := max(0, slices.Index(a.networks, selected))
	n := a.networks[index]
	gen := n.generation
	valid := func() bool { return gen == n.generation && slices.Contains(a.networks, n) }
	show := func(other *network, k int) { a.dismiss(); a.diagnosticPage(other, k) }
	networks := slices.Clone(a.networks)
	var labels []string
	for _, other := range networks {
		status := retryStatus(other)
		if other.status == "connected" {
			snap := other.diagnosticSnapshot()
			status = snap.Status + " · " + snap.Latency
		}
		labels = append(labels, tview.Escape(clean(other.displayName()+" · "+status)))
	}
	f := tview.NewForm().SetItemPadding(0).SetCancelFunc(a.dismiss)
	pick := tview.NewDropDown().SetLabel("Network ").SetOptions(labels, nil).SetCurrentOption(index)
	pick.SetSelectedFunc(func(_ string, i int) {
		if i != index {
			show(networks[i], page)
		}
	})
	section := tview.NewDropDown().SetLabel("View ").SetOptions(core.DiagnosticPages, nil).SetCurrentOption(page)
	section.SetSelectedFunc(func(_ string, k int) {
		if k != page {
			show(n, k)
		}
	})
	f.AddFormItem(pick).AddFormItem(section)
	snap := n.diagnosticSnapshot()
	detail := ""
	var targets []string
	switch page {
	case 0:
		detail = snap.Overview() + "\n" + snap.Sparkline() + "\n" + snap.PingSummary()
		if n.connectionError != "" {
			detail += "\n" + clean(n.connectionError)
		}
		if !n.recovery.Lost.IsZero() && !n.recovery.Active {
			detail += "\n" + recoverySummary(n)
		}
		for _, b := range n.state.Buffers {
			if t := n.recovery.Targets[n.state.Roster.Fold(b.Name)]; t != nil {
				if t.Count > 0 {
					targets = append(targets, b.Name)
				}
				if t.Missing {
					detail += "\n" + clean(b.Name) + " · history may be incomplete"
				}
			}
		}
	case 1:
		detail = snap.CapabilityText()
	case 2:
		detail = snap.ServerLog()
	case 3:
		detail = snap.Report()
	}
	height := 13
	if len(snap.InjectedFields) > 0 && page == 0 {
		height = 18
	}
	f.AddTextView("", detail, 0, height, false, true)
	if page == 3 {
		f.AddButton("Copy report", func() { a.copyTerminalText(detail, "Report copied") })
	}
	if len(targets) > 0 {
		target := tview.NewDropDown().SetLabel("Recovered ").SetOptions(targets, nil).SetCurrentOption(0)
		f.AddFormItem(target)
		f.AddButton("Review", func() {
			a.dismiss()
			i, _ := target.GetCurrentOption()
			name := targets[i]
			sel := selection{n, name}
			t := n.recovery.Targets[n.state.Roster.Fold(name)]
			if !valid() || t == nil || !a.selectionExists(sel) {
				return
			}
			a.selectBuffer(sel)
			if row := a.transcript().position(entryKey(t.First)); row >= 0 {
				a.selectRow(row)
			}
		})
	}
	if page == 0 {
		if n.status == "connected" {
			f.AddButton("Connection", func() {
				a.dismiss()
				if !valid() {
					return
				}
				actions := tview.NewForm()
				back := func() { show(n, page) }
				actions.AddButton("Cancel", back).AddButton("Reconnect", func() {
					a.dismiss()
					if valid() {
						a.reconnect(n)
					}
				}).AddButton("Disconnect", func() {
					a.dismiss()
					if valid() {
						a.disconnectNetwork(n)
					}
				}).SetCancelFunc(back)
				a.modal("Connection · "+tview.Escape(clean(n.displayName())), actions)
			})
		} else if n.status != "connecting" && n.status != "waiting for bouncer" {
			f.AddButton("Reconnect", func() {
				a.dismiss()
				if valid() {
					a.reconnect(n)
				}
			})
		}
		if !n.recovery.RetryAt.IsZero() {
			f.AddButton("Cancel retry", func() {
				a.dismiss()
				if !valid() {
					return
				}
				n.generation++
				n.diagnostics.Retry(0)
				n.recovery.RetryPaused = true
				n.recovery.RetryAt = time.Time{}
				n.status = "disconnected"
				a.render()
			})
		}
		if n.recovery.RetryPaused && n.ctx != nil && n.ctx.Err() == nil && n.status == "disconnected" {
			f.AddButton("Resume retry", func() {
				a.dismiss()
				if valid() && n.recovery.RetryPaused {
					a.scheduleRetry(n, core.ReconnectDelay(n.retry.Attempts-1))
				}
			})
		}
		if !n.recovery.Active && !n.recovery.Lost.IsZero() {
			f.AddButton("Dismiss notice", func() {
				a.dismiss()
				if valid() {
					n.recovery.Lost = time.Time{}
					a.render()
				}
			})
		}
	}
	if page == 2 || page == 0 {
		f.AddButton("Server", func() {
			a.dismiss()
			if valid() {
				a.selectBuffer(selection{n, "Server"})
			}
		})
	}
	f.AddButton("Refresh", func() { show(n, page) }).AddButton("Close", a.dismiss)
	a.modal("Network status · "+core.DiagnosticPages[page], f)
}
