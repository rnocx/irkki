package tui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rivo/tview"
)

// sharingHint is the one-line summary shown in the settings hub.
func (a *app) sharingHint() string {
	d := core.CurrentSharing()
	host := d.Jirafeau
	if d.Service == "Litterbox" {
		host = "litterbox"
		if d.Litterbox != "" {
			host = d.Litterbox
		}
	}
	return fmt.Sprintf("uploads: %s %s", d.Service, strings.TrimPrefix(host, "https://"))
}

// sharingDialog edits the default upload and PrivateBin hosts. They live in
// the [sharing] table of config.toml, so a hand edit and this dialog agree.
func (a *app) sharingDialog() {
	cfg, _ := core.LoadConfig()
	shown := cfg.SharingOrEmpty()
	services := []string{"Jirafeau", "Litterbox"}
	form := tview.NewForm()
	service := tview.NewDropDown().SetLabel("Default upload service ").SetOptions(services, nil)
	service.SetCurrentOption(slices.Index(services, core.ResolveSharing(shown).Service))
	jirafeau := tview.NewInputField().SetLabel("Jirafeau server ").SetText(shown.JirafeauServer).SetPlaceholder("default: " + core.ResolveSharing(core.SharingSettings{}).Jirafeau)
	litterbox := tview.NewInputField().SetLabel("Litterbox server ").SetText(shown.LitterboxServer).SetPlaceholder("blank for litterbox.catbox.moe")
	privatebin := tview.NewInputField().SetLabel("PrivateBin server ").SetText(shown.PrivateBinServer).SetPlaceholder("default: " + core.ResolveSharing(core.SharingSettings{}).PrivateBin)
	for _, item := range []tview.FormItem{service, jirafeau, litterbox, privatebin} {
		form.AddFormItem(item)
	}
	form.AddTextView("Note", "Blank fields use the built-in hosts. Each upload dialog can still pick another host for a single send. The same values live under [sharing] in config.toml.", 55, 4, false, false)
	form.AddButton("Save", func() {
		_, name := service.GetCurrentOption()
		next := core.SharingSettings{UploadService: name, JirafeauServer: jirafeau.GetText(), LitterboxServer: litterbox.GetText(), PrivateBinServer: privatebin.GetText()}
		if err := core.ValidateSharing(next); err != nil {
			a.message(err.Error())
			return
		}
		if a.persist {
			if err := core.SaveSharing(next); err != nil {
				a.message("Could not save sharing settings: " + err.Error())
				return
			}
		}
		a.dismiss()
		a.message("Sharing settings saved")
	}).AddButton("Back", func() { a.dismiss(); a.settingsClassicHub() }).AddButton("Cancel", a.dismiss)
	a.modal("File sharing", form)
}
