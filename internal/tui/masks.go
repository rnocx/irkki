package tui

import (
	"strings"
	"time"

	"github.com/rivo/tview"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
)

func (a *app) openMasks() {
	s := a.selected
	n := s.n
	if n == nil || !s.isChannel() || n.status != "connected" || n.irc == nil && n.relay == nil {
		a.message("Select a connected channel first")
		return
	}
	if a.injectedReadOnly() {
		a.message("Injected requires send access for MODE queries")
		return
	}
	channel, gen, id := pasteTarget(s), n.generation, n.remote[s.name]
	server := serverOf(n.metadata[s.name])
	if n.relay != nil && (id == 0 || server == "") {
		a.message("No channel binding for this relay")
		return
	}
	form := tview.NewForm()
	kind := tview.NewDropDown().SetLabel("List ").SetOptions(core.MaskKinds, nil).SetCurrentOption(0)
	filter := tview.NewInputField().SetLabel("Search ")
	matches := tview.NewDropDown().SetLabel("Entries ")
	mask := tview.NewInputField().SetLabel("Mask ")
	status := tview.NewTextView().SetWrap(true)
	status.SetSize(3, 44)
	var list *core.MaskList
	display := func() {
		if list == nil {
			return
		}
		status.SetText(clean(list.Status()))
		entries := list.Filter(filter.GetText())
		options := []string{"Select a mask"}
		for _, e := range entries {
			options = append(options, clean(e.String()))
		}
		matches.SetOptions(options, func(_ string, index int) {
			if index > 0 && index <= len(entries) {
				mask.SetText(entries[index-1].Mask)
			}
		}).SetCurrentOption(0)
	}
	load := func(op string) {
		if n.generation != gen || n.status != "connected" || n.relay != nil && n.remote[s.name] != id {
			status.SetText("Connection changed. Reopen the dialog.")
			return
		}
		index, _ := kind.GetCurrentOption()
		current := core.NewMaskList(channel, index)
		if list != nil && list.Loading && list.Mode == current.Mode {
			status.SetText("Wait for the current list before making a change.")
			return
		}
		request, err := current.Request(op, mask.GetText())
		if err != nil {
			status.SetText(err.Error())
			return
		}
		list, n.masks, n.maskServer = current, current, server
		current.Changed = func() {
			if n.masks == current {
				display()
			}
		}
		mask.SetText("")
		display()
		client, rs := n.irc, n.relay
		go func() {
			err := request(func(action irc.ToolAction) error {
				if client != nil {
					return client.Tool(action)
				}
				return rs.Input(id, action.RelayCommand())
			})
			if err != nil {
				a.post(func() {
					if n.masks == current {
						current.Finish(err.Error())
					}
				})
			}
		}()
		time.AfterFunc(30*time.Second, func() {
			a.post(func() {
				if n.masks == current && current.Loading {
					current.Finish("No list reply. Check channel permissions and refresh.")
				}
			})
		})
	}
	kind.SetSelectedFunc(func(_ string, _ int) { filter.SetText(""); load("") })
	filter.SetChangedFunc(func(string) { display() })
	close := func() {
		if n.masks == list {
			n.masks = nil
		}
		a.dismiss()
	}
	form.AddFormItem(kind).AddFormItem(filter).AddFormItem(matches).AddFormItem(mask).AddFormItem(status)
	form.AddButton("Refresh", func() { load("") }).AddButton("Add", func() { load("+") }).AddButton("Remove", func() { load("-") }).AddButton("Close", close).SetCancelFunc(close)
	a.modal("Channel management · "+tview.Escape(clean(strings.TrimSpace(n.bufferPath(s.name)))), form)
	load("")
}
