package ui

import (
	"fmt"
	"slices"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"github.com/rnocx/irkki/internal/scripthost"
)

func (v *view) diagnosticIRC() *irc.Client {
	client, _ := v.client.(*irc.Client)
	return client
}

func (v *view) diagnosticSnapshot() core.NetworkSnapshot {
	channels := 0
	for _, ch := range v.channels {
		if isChannel(ch) && (!v.ready || v.isRelay() || v.roster.Has(ch)) {
			channels++
		}
	}
	p := v.profile
	if v.relayOwner != nil {
		p = v.relayOwner.profile
	}
	return v.diagnostics.Snapshot(p, v.diagnosticIRC(), v.ready, v.nick, channels)
}

func (v *view) networkStatus() { v.openDiagnostics(0) }

func (v *view) openDiagnostics(page int) {
	views := []*view{v}
	if v.workspace != nil {
		views = nil
		for _, n := range v.workspace.networks {
			views = append(views, n.view)
		}
	}
	if len(views) == 0 {
		return
	}
	var labels []string
	for i, other := range views {
		name := other.profile.Name
		if name == "" {
			name = "New connection"
		}
		snap := other.diagnosticSnapshot()
		label := fmt.Sprintf("%d  %s · %s", i+1, scripthost.Clean(name), snap.Status)
		if other.ready {
			label += " · " + snap.Latency
		}
		labels = append(labels, label)
	}
	pick := widget.NewSelect(labels, nil)
	pick.SetSelectedIndex(max(0, slices.Index(views, v)))
	body := container.NewVBox()
	scroll := container.NewVScroll(body)
	actions := container.NewHBox()
	tabs := container.NewHBox()
	var popup dialog.Dialog
	var render func()
	selected := func() *view { return views[pick.SelectedIndex()] }
	for i, label := range core.DiagnosticPages {
		tabs.Add(flatButton(label, func() { page = i; render() }))
	}
	render = func() {
		other := selected()
		gen := other.generation
		valid := func() bool {
			if v.workspace == nil {
				return true
			}
			return slices.ContainsFunc(v.workspace.networks, func(n *networkTab) bool { return n.view == other })
		}
		if !valid() {
			popup.Hide()
			v.networkStatus()
			return
		}
		snap := other.diagnosticSnapshot()
		body.RemoveAll()
		actions.RemoveAll()
		for i, obj := range tabs.Objects {
			b := obj.(*widget.Button)
			b.Importance = widget.LowImportance
			if i == page {
				b.Importance = widget.HighImportance
			}
			b.Refresh()
		}
		text := func(value string, mono bool) {
			label := widget.NewLabel(value)
			label.TextStyle.Monospace = mono
			label.Wrapping = fyne.TextWrapWord
			body.Add(label)
		}
		action := func(label string, fn func()) *widget.Button {
			b := flatButton(label, func() {
				popup.Hide()
				if valid() && gen == other.generation {
					fn()
				} else {
					v.networkStatus()
				}
			})
			actions.Add(b)
			return b
		}
		switch page {
		case 0:
			if other.ready {
				text(snap.Status+" · "+snap.Latency, false)
			} else if other.connectionStatus != "" {
				text(other.connectionStatus, false)
			}
			cols := 2
			if v.w.Canvas().Size().Width < 550 {
				cols = 1
			}
			fields := container.NewGridWithColumns(cols)
			for _, field := range snap.Fields() {
				key := widget.NewLabel(field[0])
				key.Importance = widget.LowImportance
				value := widget.NewLabelWithStyle(field[1], fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
				value.Wrapping = fyne.TextWrapWord
				fields.Add(container.NewBorder(nil, nil, key, nil, value))
			}
			body.Add(fields)
			if len(snap.Samples) > 0 {
				body.Add(pingGraph(snap.Samples))
			}
			text(snap.PingSummary(), false)
			if other.connectionError != "" {
				text(scripthost.Clean(other.connectionError), false)
			}
			if other.ready && !other.recovery.Lost.IsZero() {
				text(other.recoverySummary(), false)
				body.Add(flatButton("Dismiss notice", func() {
					if valid() && other.generation == gen {
						other.recovery.Lost = time.Time{}
						other.refreshRecovery()
					}
					render()
				}))
			}
			for _, target := range other.channels {
				t := other.recovery.Targets[other.roster.Fold(target)]
				if t == nil || t.Count == 0 && !t.Missing {
					continue
				}
				desc := fmt.Sprintf("%s · %d recovered", target, t.Count)
				if t.Missing {
					desc += " · history may be incomplete"
				}
				label := widget.NewLabel(desc)
				label.Truncation = fyne.TextTruncateEllipsis
				if t.Count > 0 {
					body.Add(container.NewBorder(nil, nil, nil, flatButton("Review", func() {
						popup.Hide()
						if valid() && gen == other.generation {
							other.reviewHistory(target)
						}
					}), label))
				} else {
					body.Add(label)
				}
			}
			if other.relayOwner == nil {
				if other.ready {
					action("Disconnect", func() {
						dialog.ShowConfirm("Disconnect", "Disconnect "+other.profile.Name+"?", func(ok bool) {
							if ok && valid() && other.generation == gen {
								other.disconnect()
							}
						}, v.w)
					})
				}
				if !other.recovery.RetryAt.IsZero() {
					action("Cancel retry", other.cancelRetry)
				}
				if other.recovery.RetryPaused && other.sessionContext != nil && other.sessionContext.Err() == nil {
					action("Resume retry", func() {
						if other.recovery.RetryPaused {
							other.scheduleRetry(core.ReconnectDelay(other.retry.Attempts - 1))
						}
					})
				}
				if other.ready || other.canRetryNow() {
					action("Reconnect", other.retryNow)
				}
			} else {
				text("Connection controls are on the parent relay.", false)
			}
		case 1:
			text(snap.CapabilityText(), false)
		case 2:
			text(snap.ServerLog(), true)
		case 3:
			report := snap.Report()
			text("Includes the server hostname when available. Excludes chat, account details and raw logs.", false)
			text(report, true)
			copyButton := flatButton("Copy report", nil)
			copyButton.OnTapped = func() { v.w.Clipboard().SetContent(report); copyButton.SetText("Copied") }
			actions.Add(copyButton)
		}
		if page == 0 || page == 2 {
			action("Server", func() { other.jumpBuffer("Server") })
		}
		actions.Add(flatButton("Refresh", func() {
			popup.Hide()
			if valid() {
				other.openDiagnostics(page)
			} else {
				v.networkStatus()
			}
		}))
		scroll.ScrollToTop()
	}
	pick.OnChanged = func(string) { render() }
	top := container.NewVBox(pick, container.NewHScroll(tabs), widget.NewSeparator())
	popup = dialog.NewCustom("Network status", "Close", container.NewBorder(top, container.NewHScroll(actions), nil, nil, scroll), v.w)
	render()
	size := v.w.Canvas().Size()
	popup.Resize(fyne.NewSize(min(600, max(320, size.Width-40)), min(540, max(280, size.Height-40))))
	popup.Show()
}

// Draw measured replies only. A missing PONG breaks the line.
type pingLayout struct{ samples []irc.PingSample }

func (l pingLayout) MinSize([]fyne.CanvasObject) fyne.Size { return fyne.NewSize(120, 54) }
func (l pingLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	peak := time.Nanosecond
	for _, p := range l.samples {
		peak = max(peak, p.RTT)
	}
	var last fyne.Position
	for i, p := range l.samples {
		pos := fyne.NewPos(4+float32(i)*(size.Width-8)/float32(max(1, len(l.samples)-1)), size.Height-4-float32(p.RTT)/float32(peak)*(size.Height-8))
		dot := objects[2*i+1]
		dot.Move(pos.Subtract(fyne.NewPos(3, 3)))
		dot.Resize(fyne.NewSize(6, 6))
		line := objects[2*i].(*canvas.Line)
		if i > 0 && !p.Missed && !l.samples[i-1].Missed {
			line.Position1 = last
			line.Position2 = pos
			line.Refresh()
		}
		last = pos
	}
}

func pingGraph(samples []irc.PingSample) fyne.CanvasObject {
	var objects []fyne.CanvasObject
	for i, p := range samples {
		line := canvas.NewLine(accent)
		line.StrokeWidth = 2
		if i == 0 || p.Missed || samples[i-1].Missed {
			line.Hide()
		}
		dot := canvas.NewCircle(accent)
		if p.Missed {
			dot.FillColor = readable(activePalette.ANSI[1])
		}
		objects = append(objects, line, dot)
	}
	return container.New(pingLayout{samples}, objects...)
}
