package ui

import (
	"fyne.io/fyne/v2"
	"github.com/rnocx/irkki/internal/keybind"
)

func (v *view) installViewMenu(keys keybind.Bindings) {
	item := func(label, binding string, action func()) *fyne.MenuItem {
		entry := fyne.NewMenuItem(label, action)
		for _, text := range keys[binding] {
			if stroke, err := keybind.Parse(text); err == nil {
				entry.Shortcut = desktopShortcut(stroke)
				break
			}
		}
		return entry
	}
	v.showNetworks = item("Show Networks", "buffers", v.toggleBuffers)
	v.showMembers = item("Show Members", "nicks", v.toggleNicks)
	v.showNetworks.Checked = v.bufferPanel.Visible()
	v.showMembers.Checked = v.nickPanel.Visible()
	v.showMembers.Disabled = !isChannel(v.target)
	v.viewMenu = fyne.NewMainMenu(fyne.NewMenu("View",
		v.showNetworks,
		v.showMembers,
		fyne.NewMenuItemSeparator(),
		item("Find in Buffer", "search", v.toggleSearch),
		item("Settings", "settings", v.showSettings),
	))
	v.w.SetMainMenu(v.viewMenu)
}

func (v *view) refreshViewMenu() {
	if v.viewMenu == nil || v.w.MainMenu() != v.viewMenu {
		return
	}
	networks, members := v.bufferPanel.Visible(), v.nickPanel.Visible()
	membersDisabled := !isChannel(v.target)
	if v.showNetworks.Checked == networks && v.showMembers.Checked == members && v.showMembers.Disabled == membersDisabled {
		return
	}
	v.showNetworks.Checked = networks
	v.showMembers.Checked = members
	v.showMembers.Disabled = membersDisabled
	v.viewMenu.Refresh()
}
