package ui

import (
	"fmt"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	"github.com/rnocx/irkki/internal/irc"
	"sort"
	"strconv"
	"strings"
	"time"
)

type listedChannel struct {
	Name, Topic string
	Users       int
}
type channelBrowser struct {
	entries                    map[string]listedChannel
	results                    []listedChannel
	loading, closed, truncated bool
	generation                 int
	popup                      dialog.Dialog
	list                       *widget.List
	status                     *widget.Label
	query, minUsers            *widget.Entry
	sort                       *widget.Select
	hideJoined                 *widget.Check
	lastRefresh                time.Time
}

func (v *view) stopBrowser() {
	if b := v.browser; b != nil {
		b.loading = false
		b.closed = true
		b.popup.Hide()
		v.browser = nil
	}
}
func (v *view) refreshBrowser() {
	b := v.browser
	if b == nil || b.closed {
		return
	}
	b.results = nil
	q := strings.ToLower(b.query.Text)
	minimum, _ := strconv.Atoi(b.minUsers.Text)
	for _, entry := range b.entries {
		if entry.Users < minimum || !strings.Contains(strings.ToLower(entry.Name+" "+entry.Topic), q) || (b.hideJoined.Checked && v.roster.Has(entry.Name)) {
			continue
		}
		b.results = append(b.results, entry)
	}
	sort.Slice(b.results, func(i, j int) bool {
		if b.sort.Selected == "Members" && b.results[i].Users != b.results[j].Users {
			return b.results[i].Users > b.results[j].Users
		}
		return strings.ToLower(b.results[i].Name) < strings.ToLower(b.results[j].Name)
	})
	b.list.UnselectAll()
	b.list.Refresh()
	status := fmt.Sprintf("%d channels · %d matching", len(b.entries), len(b.results))
	if b.loading {
		status += " · loading"
	}
	if b.truncated {
		status += " · first 10,000 retained"
	}
	b.status.SetText(status)
	b.lastRefresh = time.Now()
}
func (v *view) showChannelBrowser(query string) {
	if v.browser != nil && v.browser.generation == v.generation {
		v.browser.closed = false
		v.browser.query.SetText(query)
		v.browser.popup.Show()
		v.refreshBrowser()
		return
	}
	b := &channelBrowser{entries: map[string]listedChannel{}, generation: v.generation}
	v.browser = b
	b.query = widget.NewEntry()
	b.query.SetPlaceHolder("Search channel names and topics")
	b.query.SetText(query)
	b.minUsers = widget.NewEntry()
	b.minUsers.SetText("10")
	b.sort = widget.NewSelect([]string{"Members", "Name"}, nil)
	b.sort.SetSelected("Members")
	b.hideJoined = widget.NewCheck("Hide joined", nil)
	b.hideJoined.SetChecked(true)
	b.status = widget.NewLabel("Fetch a channel list from the connected server")
	b.list = widget.NewList(func() int { return len(b.results) }, func() fyne.CanvasObject { l := widget.NewLabel(""); l.Truncation = fyne.TextTruncateEllipsis; return l }, func(i widget.ListItemID, o fyne.CanvasObject) {
		e := b.results[i]
		o.(*widget.Label).SetText(fmt.Sprintf("%-24s %6d  %s", e.Name, e.Users, e.Topic))
	})
	selected := ""
	b.list.OnSelected = func(i widget.ListItemID) { selected = b.results[i].Name }
	b.query.OnChanged = func(string) { selected = ""; v.refreshBrowser() }
	b.minUsers.OnChanged = b.query.OnChanged
	b.sort.OnChanged = b.query.OnChanged
	b.hideJoined.OnChanged = func(bool) { selected = ""; v.refreshBrowser() }
	fetch := func() {
		if b.loading {
			return
		}
		if b.generation != v.generation || !v.ready || v.client == nil {
			dialog.ShowInformation("Not connected", "Connect before requesting the channel list.", v.w)
			return
		}
		b.entries = map[string]listedChannel{}
		b.loading = true
		b.truncated = false
		v.refreshBrowser()
		c, gen := v.client, v.generation
		go func() {
			err := c.List()
			if err != nil {
				fyne.Do(func() {
					if v.browser == b && gen == v.generation {
						b.loading = false
						v.refreshBrowser()
						dialog.ShowError(err, v.w)
					}
				})
			}
		}()
	}
	join := func() {
		if selected == "" {
			return
		}
		ch := selected
		if b.generation != v.generation {
			return
		}
		v.reopenClosedBuffer(ch)
		v.perform(func(c chatClient) error { return c.Join(ch) }, func() { b.popup.Hide() })
	}
	controls := container.NewHBox(widget.NewLabel("Min users"), container.NewGridWrap(fyne.NewSize(70, 24), b.minUsers), b.sort, b.hideJoined, flatButton("[fetch]", fetch), flatButton("[join selected]", join))
	b.query.OnSubmitted = func(string) {
		if selected == "" && len(b.results) > 0 {
			selected = b.results[0].Name
		}
		join()
	}
	b.popup = dialog.NewCustom("Channel browser", "Close", container.NewBorder(container.NewVBox(b.query, controls, b.status), nil, nil, nil, b.list), v.w)
	b.popup.SetOnClosed(func() { b.closed = true })
	b.popup.Resize(fyne.NewSize(820, 440))
	b.popup.Show()
	if v.ready && v.client != nil {
		fetch()
	}
}
func (v *view) browserMessage(m irc.Message) bool {
	b := v.browser
	if b == nil || b.generation != v.generation {
		return false
	}
	p := m.Params
	switch m.Command {
	case "321":
		return true
	case "322":
		if !b.loading || len(p) < 4 {
			return true
		}
		users, err := strconv.Atoi(p[2])
		if err != nil || users < 0 {
			return true
		}
		if len(b.entries) >= 10000 {
			b.truncated = true
		} else {
			b.entries[v.roster.Fold(p[1])] = listedChannel{p[1], p[3], users}
		}
		if time.Since(b.lastRefresh) > 250*time.Millisecond {
			v.refreshBrowser()
		}
		return true
	case "323":
		b.loading = false
		v.refreshBrowser()
		return true
	case "263", "416":
		if b.loading {
			b.loading = false
			v.refreshBrowser()
		}
		return false
	case "421":
		if len(p) > 1 && p[1] == "LIST" {
			b.loading = false
			v.refreshBrowser()
		}
		return false
	}
	return false
}
