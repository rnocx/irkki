//go:build cgo && !ci

package gioui

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"gioui.org/font"
	"gioui.org/font/opentype"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/widget"
	"gioui.org/x/explorer"

	"github.com/rnocx/irkki/internal/appearance"
	"github.com/rnocx/irkki/internal/core"
)

// Theme import, custom font files and the Sharing tab.
//
// Not possible with Gio, and so not offered: window opacity (Gio has no
// translucent windows) and the wallpaper-adaptive theme, which Fyne paired with
// window opacity.

const (
	maxThemeBytes = 64 << 10
	maxFontBytes  = 10 << 20
	maxCustom     = 20
	customPrefix  = "Custom: "
)

// importTheme adds a Ghostty-style theme file to the custom themes, makes it
// the current theme and saves the list, as the terminal client does.
func (a *App) importTheme(name string, data []byte) error {
	if len(data) > maxThemeBytes {
		return errors.New("a theme file must be at most 64 KiB")
	}
	if _, err := appearance.ParseTheme(name, string(data)); err != nil {
		return err
	}
	replaced := false
	for i, c := range a.customThemes {
		if c.Name == name {
			a.customThemes[i].Text, replaced = string(data), true
		}
	}
	if !replaced {
		if len(a.customThemes) >= maxCustom {
			return errors.New("the custom theme limit (20) is reached")
		}
		a.customThemes = append(a.customThemes, appearance.CustomTheme{Name: name, Text: string(data)})
	}
	a.settings.catalog = appearance.Catalog(a.customThemes)
	a.settings.themes = appearance.Names(a.settings.catalog)
	a.setPalette(a.settings.catalog[name])
	custom := make([]core.CustomTheme, len(a.customThemes))
	for i, c := range a.customThemes {
		custom[i] = core.CustomTheme{Name: c.Name, Text: c.Text}
	}
	a.saveTheme(func(t *core.ThemeSettings) { t.Name, t.CustomThemes = name, custom })
	return nil
}

// importThemeFile reads a theme from disk.
func (a *App) importThemeFile(path string) error {
	data, err := readLimited(path, maxThemeBytes)
	if err != nil {
		return err
	}
	return a.importTheme(filepath.Base(path), data)
}

func readLimited(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s is larger than %d KiB", filepath.Base(path), limit>>10)
	}
	return data, nil
}

// useFontFile makes a TTF or OTF file the transcript font. The face joins the
// shaper under the name "Custom: file".
func (a *App) useFontFile(path string) error {
	data, err := readLimited(path, maxFontBytes)
	if err != nil {
		return err
	}
	face, err := opentype.Parse(data)
	if err != nil {
		return fmt.Errorf("choose a single-face TTF or OTF font: %w", err)
	}
	name := customPrefix + strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	a.setCustomFace(name, face)
	a.fontFile = path
	a.setFont(name, a.fontSize())
	a.saveDesktop(func(d *core.DesktopSettings) { d.Font, d.FontFile = name, path })
	return nil
}

// setCustomFace registers the face, replacing an earlier custom one.
func (a *App) setCustomFace(name string, face opentype.Face) {
	faces := make([]font.FontFace, 0, len(a.faces)+1)
	for _, f := range a.faces {
		if !strings.HasPrefix(string(f.Font.Typeface), customPrefix) {
			faces = append(faces, f)
		}
	}
	faces = append(faces, font.FontFace{Font: font.Font{Typeface: font.Typeface(name)}, Face: face})
	a.faces = faces
	a.th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(faces))
	a.customFont = name
}

// pickFile opens the system picker and hands the chosen file's path to use. A
// picker that gives only a stream (some platforms) cannot be remembered by
// path, so it is refused with a hint.
func (a *App) pickFile(what string, use func(path string) error) {
	if a.expl == nil {
		a.settings.note = "The file picker could not be started."
		return
	}
	expl := a.expl
	go func() {
		rc, err := expl.ChooseFile()
		path := ""
		if err == nil {
			if f, ok := rc.(interface{ Name() string }); ok {
				path = f.Name()
			}
			rc.Close()
			if path == "" {
				err = errors.New("the picker did not give a file path")
			}
		}
		a.update(func() {
			switch {
			case errors.Is(err, explorer.ErrUserDecline):
			case err != nil:
				a.settings.note = "Could not choose " + what + ": " + err.Error()
			default:
				if err := use(path); err != nil {
					a.settings.note = "Could not use " + what + ": " + err.Error()
				} else {
					a.settings.note = "Using " + filepath.Base(path)
				}
			}
		})
	}()
}

// ---- Sharing tab -------------------------------------------------------------

type sharingForm struct {
	service            int // index into sharingServices
	chips              [2]widget.Clickable
	jirafeau, litter   widget.Editor
	privatebin         widget.Editor
	saveBtn            widget.Clickable
	serviceWasUnset    bool
	initialServiceName string
}

var sharingServices = []string{"Jirafeau", "Litterbox"}

func (f *sharingForm) load(c core.SharingSettings) {
	for _, e := range []*widget.Editor{&f.jirafeau, &f.litter, &f.privatebin} {
		e.SingleLine = true
	}
	r := core.ResolveSharing(c)
	f.service = 0
	for i, s := range sharingServices {
		if s == r.Service {
			f.service = i
		}
	}
	f.serviceWasUnset = strings.TrimSpace(c.UploadService) == ""
	f.initialServiceName = sharingServices[f.service]
	f.jirafeau.SetText(c.JirafeauServer)
	f.litter.SetText(c.LitterboxServer)
	f.privatebin.SetText(c.PrivateBinServer)
}

// settings reads the form back. The service stays blank when it was blank and
// untouched, so the built-in default keeps applying.
func (f *sharingForm) settings() core.SharingSettings {
	s := core.SharingSettings{
		UploadService:    sharingServices[f.service],
		JirafeauServer:   f.jirafeau.Text(),
		LitterboxServer:  f.litter.Text(),
		PrivateBinServer: f.privatebin.Text(),
	}.Cleaned()
	if f.serviceWasUnset && sharingServices[f.service] == f.initialServiceName {
		s.UploadService = ""
	}
	return s
}

// saveSharingForm validates and stores the Sharing tab.
func (a *App) saveSharingForm() {
	s := a.settings.share.settings()
	if err := core.ValidateSharing(s); err != nil {
		a.settings.note = err.Error()
		return
	}
	a.settings.note = "Saved. Upload and paste dialogs use these hosts from now on."
	if !a.mgr.Persist {
		return
	}
	go func() {
		err := core.SaveSharing(s)
		a.update(func() {
			if err != nil {
				a.settings.note = "Not saved: " + err.Error()
			}
		})
	}()
}

func (a *App) settingsSharing(gtx layout.Context) layout.Dimensions {
	f := &a.settings.share
	for i := range f.chips {
		if f.chips[i].Clicked(gtx) {
			f.service = i
		}
	}
	if f.saveBtn.Clicked(gtx) {
		a.saveSharingForm()
	}
	defaults := core.ResolveSharing(core.SharingSettings{})
	svc := func(gtx layout.Context) layout.Dimensions {
		items := make([]layout.Widget, len(sharingServices))
		for i, name := range sharingServices {
			i, name := i, name
			items[i] = func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return f.chips[i].Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						bg, fg := a.col.Panel, a.col.Fg
						if f.service == i {
							bg, fg = a.col.Selection, a.col.Accent
						}
						return background(gtx, bg, 14, func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: 12, Right: 12, Top: 5, Bottom: 5}.Layout(gtx, a.sans(13, fg, name).Layout)
						})
					})
				})
			}
		}
		return flow(gtx, items)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(a.formRow("Default upload service", svc)),
		layout.Rigid(a.formRow("Jirafeau server", a.field(&f.jirafeau, defaults.Jirafeau))),
		layout.Rigid(a.formRow("Litterbox server", a.field(&f.litter, "blank for litterbox.catbox.moe"))),
		layout.Rigid(a.formRow("PrivateBin server", a.field(&f.privatebin, defaults.PrivateBin))),
		layout.Rigid(a.sans(12, a.col.Muted, "Blank fields use the built-in hosts. Each upload dialog can still pick another host for one send. The same values live under [sharing] in config.toml.").Layout),
		layout.Rigid(spacer(0, 10)),
		layout.Rigid(a.button(&f.saveBtn, "Save sharing settings", true)),
	)
}

// loadFontFile registers a saved font file at start, under the saved name.
func (a *App) loadFontFile(path, name string) error {
	data, err := readLimited(path, maxFontBytes)
	if err != nil {
		return err
	}
	face, err := opentype.Parse(data)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(name, customPrefix) {
		name = customPrefix + strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	a.setCustomFace(name, face)
	a.fontFile = path
	return nil
}
