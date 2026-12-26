//go:build cgo && !ci

package gioui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/rnocx/irkki/internal/session"
)

// The channel browser is /list: the server's channel list in a searchable
// overlay, newest answers first by size, with a click to join.

type browserState struct {
	open     bool
	net      *network
	gen      int
	query    widget.Editor
	min      widget.Editor
	hideJoin widget.Bool
	byName   bool
	list     widget.List
	fetch    widget.Clickable
	closeB   widget.Clickable
	sortBtn  widget.Clickable
	results  []session.ListedChannel
	stamp    time.Time
	filter   string
	lastList *session.ChannelList
}

func (a *App) openBrowser(n *network, query string) {
	b := &a.browser
	if n == nil || (n.Client == nil || !n.Ready) && !(a.demo && n != nil && n.List != nil) {
		a.showNotice("Not connected", "Connect before requesting the channel list.")
		return
	}
	if !a.demo {
		target, err := n.ChannelBrowserNetwork()
		if err != nil {
			a.showNotice("Channel browser", err.Error())
			return
		}
		n = a.netOf(target)
	}
	*b = browserState{open: true, net: n, gen: n.Gen}
	b.query.SingleLine, b.min.SingleLine = true, true
	b.query.SetText(query)
	b.min.SetText("0")
	b.hideJoin.Value = true
	b.list.Axis = layout.Vertical
	a.focusTag = &b.query
	a.fetchList()
}

func (a *App) closeBrowser() {
	a.browser.open = false
	a.wantFocus = true
}

// fetchList sends LIST; the answer is gathered by the session layer.
func (a *App) fetchList() {
	b := &a.browser
	n := b.net
	if a.demo || n.Client == nil || !n.Ready {
		return
	}
	if n.List != nil {
		n.List.Expire(time.Now())
		if n.List.Loading {
			return
		}
	}
	request := n.BeginList()
	b.list.Position = layout.Position{}
	c, gen := n.Client, n.Gen
	go func() {
		if err := c.List(); err != nil {
			a.update(func() {
				if n.Gen == gen && n.List == request && request.Loading {
					request.Fail("Cannot list channels. " + err.Error())
				}
			})
		}
	}()
}

// filtered applies the query, minimum size and sort to the gathered list.
func (a *App) browserResults() []session.ListedChannel {
	b := &a.browser
	n := b.net
	if n.List == nil {
		return nil
	}
	q := strings.ToLower(strings.TrimSpace(b.query.Text()))
	minimum, _ := strconv.Atoi(strings.TrimSpace(b.min.Text()))
	// Large LIST bursts can trigger a frame per row. Re-sort at most
	// four times a second while streaming, but always show the final rows.
	filter := fmt.Sprintf("%d/%t/%t/%s", minimum, b.hideJoin.Value, b.byName, q)
	if filter != b.filter {
		b.list.Position = layout.Position{}
	}
	if n.List.Loading && b.lastList == n.List && filter == b.filter && time.Since(b.stamp) < 250*time.Millisecond {
		return b.results
	}
	b.filter, b.lastList, b.stamp = filter, n.List, time.Now()
	out := b.results[:0]
	for _, e := range n.List.Entries {
		if e.Users < minimum || !strings.Contains(strings.ToLower(e.Name+" "+e.Topic), q) {
			continue
		}
		if b.hideJoin.Value && n.State.Roster.Has(e.Name) {
			continue
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if !b.byName && out[i].Users != out[j].Users {
			return out[i].Users > out[j].Users
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	b.results = out
	return out
}

func (a *App) layoutBrowser(gtx layout.Context) {
	b := &a.browser
	n := b.net
	if b.closeB.Clicked(gtx) || n.Gen != b.gen || (!a.demo && (!n.Ready || n.Client == nil)) {
		a.closeBrowser()
		return
	}
	if n.List != nil {
		n.List.Expire(time.Now())
	}
	if b.fetch.Clicked(gtx) {
		a.fetchList()
	}
	if b.sortBtn.Clicked(gtx) {
		b.byName = !b.byName
	}
	for {
		ev, ok := b.query.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			if rows := a.browserResults(); len(rows) > 0 {
				a.joinListed(rows[0].Name)
				return
			}
		}
	}
	rows := a.browserResults()
	loading := n.List != nil && n.List.Loading
	total := 0
	if n.List != nil {
		total = len(n.List.Entries)
	}
	if loading {
		gtx.Execute(op.InvalidateCmd{At: time.Now().Add(250 * time.Millisecond)})
	}
	if a.modal(gtx, 820, 50, func(gtx layout.Context) layout.Dimensions {
		status := fmt.Sprintf("%d channels · %d matching", total, len(rows))
		empty := "No channels match. Check the search, minimum users and Hide joined."
		if loading {
			status += " · loading"
			empty = "Waiting for the server’s channel list…"
		} else if n.List != nil && n.List.Error != "" {
			if total == 0 {
				empty = n.List.Error
			} else {
				status += " · " + n.List.Error
			}
		} else if total == 0 {
			empty = "The server returned no channels."
		}
		if n.List != nil && n.List.Truncated {
			status += " · first 10,000 retained"
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(a.bold(16, a.col.Fg, "Channel browser · "+n.Label()).Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: gtx.Constraints.Min} }),
					layout.Rigid(a.button(&b.closeB, "Close", false)),
				)
			}),
			layout.Rigid(spacer(0, 10)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return a.field(&b.query, "Search channel names and topics, Enter joins the first")(gtx)
			}),
			layout.Rigid(spacer(0, 8)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				sortLabel := "Sort: members"
				if b.byName {
					sortLabel = "Sort: name"
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(a.sans(13, a.col.Fg, "Min users").Layout),
					layout.Rigid(spacer(8, 0)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Max.X = gtx.Dp(70)
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return a.field(&b.min, "")(gtx)
					}),
					layout.Rigid(spacer(14, 0)),
					layout.Rigid(a.check(&b.hideJoin, "Hide joined")),
					layout.Rigid(spacer(14, 0)),
					layout.Rigid(a.button(&b.sortBtn, sortLabel, false)),
					layout.Rigid(spacer(8, 0)),
					layout.Rigid(a.button(&b.fetch, "Fetch again", false)),
				)
			}),
			layout.Rigid(spacer(0, 6)),
			layout.Rigid(a.sans(12, a.col.Muted, status).Layout),
			layout.Rigid(spacer(0, 6)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				h := min(gtx.Dp(380), gtx.Constraints.Max.Y-gtx.Dp(8))
				gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
				return a.framed(gtx, func(gtx layout.Context) layout.Dimensions {
					if len(rows) == 0 {
						return layout.Center.Layout(gtx, a.sans(14, a.col.Secondary, empty).Layout)
					}
					return a.list(gtx, &b.list, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
						return a.browserRow(gtx, rows[i])
					})
				})
			}),
		)
	}) {
		a.closeBrowser()
	}
}

func (a *App) browserRow(gtx layout.Context, e session.ListedChannel) layout.Dimensions {
	btn := a.click("list:" + e.Name)
	if btn.Clicked(gtx) {
		a.joinListed(e.Name)
		return layout.Dimensions{}
	}
	return a.clickable(gtx, btn, 4, func(gtx layout.Context) layout.Dimensions {
		bg := a.col.Bg
		bg.A = 0
		if btn.Hovered() {
			bg = a.col.Hover
		}
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return background(gtx, bg, 4, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 8, Right: 8, Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return fixedWidth(gtx, monoWidth(gtx, 13, 24), oneLine(a.mono(13, a.col.Accent, e.Name)).Layout)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return fixedWidth(gtx, monoWidth(gtx, 13, 7), a.mono(13, a.col.Muted, fmt.Sprintf("%6d", e.Users)).Layout)
					}),
					layout.Flexed(1, oneLine(a.sans(13, a.col.Fg, stripFormatting(e.Topic))).Layout),
				)
			})
		})
	})
}

func (a *App) joinListed(name string) {
	n := a.browser.net
	a.closeBrowser()
	n.Reopen(name)
	a.do(n, func(c session.Client) error { return c.Join(name) })
}
