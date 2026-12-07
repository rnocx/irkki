package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
	"github.com/rnocx/irkki/internal/core"
)

// sharingPanel builds the Sharing tab. The returned function reads the fields
// back as settings, ready to validate and store in config.toml.
func (v *view) sharingPanel() (fyne.CanvasObject, func() core.SharingSettings) {
	cfg, _ := core.LoadConfig()
	shown := cfg.SharingOrEmpty()
	defaults := core.ResolveSharing(core.SharingSettings{})
	service := widget.NewSelect([]string{"Jirafeau", "Litterbox"}, nil)
	initial := core.ResolveSharing(shown).Service
	service.SetSelected(initial)
	jirafeau := widget.NewEntry()
	jirafeau.SetText(shown.JirafeauServer)
	jirafeau.SetPlaceHolder(defaults.Jirafeau)
	litterbox := widget.NewEntry()
	litterbox.SetText(shown.LitterboxServer)
	litterbox.SetPlaceHolder("Blank for litterbox.catbox.moe")
	privatebin := widget.NewEntry()
	privatebin.SetText(shown.PrivateBinServer)
	privatebin.SetPlaceHolder(defaults.PrivateBin)
	note := widget.NewLabel("Blank fields use the built-in hosts. Each upload dialog can still pick another host for a single send. The same values live under [sharing] in config.toml.")
	note.Wrapping = fyne.TextWrapWord
	panel := container.NewVBox(
		widget.NewForm(
			widget.NewFormItem("Default upload service", service),
			widget.NewFormItem("Jirafeau server", jirafeau),
			widget.NewFormItem("Litterbox server", litterbox),
			widget.NewFormItem("PrivateBin server", privatebin),
		),
		note,
	)
	return panel, func() core.SharingSettings {
		next := core.SharingSettings{UploadService: service.Selected, JirafeauServer: jirafeau.Text, LitterboxServer: litterbox.Text, PrivateBinServer: privatebin.Text}.Cleaned()
		// Leave the service blank when it was blank and nobody changed it, so
		// the built-in default keeps applying.
		if shown.UploadService == "" && service.Selected == initial {
			next.UploadService = ""
		}
		return next
	}
}
