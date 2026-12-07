package tui

import (
	"fmt"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"
)

// Terminal drops are pasted paths, often quoted or shell-escaped. Interpret
// quoting only; never expand variables, execute commands, or alter a real path.
func filePathInput(raw string) (string, error) {
	if _, err := os.Stat(raw); err == nil {
		return raw, nil
	}
	text := strings.TrimSpace(raw)
	if _, err := os.Stat(text); err == nil {
		return text, nil
	}
	var out strings.Builder
	var quote rune
	r := []rune(text)
	for i := 0; i < len(r); i++ {
		ch := r[i]
		if ch == '\\' && quote != '\'' && i+1 < len(r) && (unicode.IsSpace(r[i+1]) || (r[i+1] == '\\' && runtime.GOOS != "windows") || r[i+1] == '\'' || r[i+1] == '"') {
			i++
			out.WriteRune(r[i])
			continue
		}
		if ch == '\'' || ch == '"' {
			if quote == 0 {
				quote = ch
				continue
			}
			if quote == ch {
				quote = 0
				continue
			}
		}
		out.WriteRune(ch)
	}
	if quote != 0 {
		return "", fmt.Errorf("close the quote around the file path")
	}
	path := out.String()
	if strings.HasPrefix(path, "file://") {
		u, err := url.Parse(path)
		if err != nil || (u.Host != "" && u.Host != "localhost") || u.RawQuery != "" || u.Fragment != "" {
			return "", fmt.Errorf("choose a local file path")
		}
		path = filepath.FromSlash(u.Path)
		if runtime.GOOS == "windows" && len(path) > 2 && (path[0] == '/' || path[0] == '\\') && path[2] == ':' {
			path = path[1:]
		}
	}
	if path == "" {
		return "", fmt.Errorf("choose a file path")
	}
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if path == "~" {
			path = home
		} else {
			path = filepath.Join(home, path[2:])
		}
	}
	return path, nil
}

func pastedImagePath(text string) (string, bool) {
	path, err := filePathInput(text)
	if err != nil {
		return "", false
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg":
	default:
		return "", false
	}
	info, err := os.Stat(path)
	return path, err == nil && info.Mode().IsRegular()
}

func (a *app) filePicker(initial string, choose func(string), cancel func()) {
	directory, _ := os.Getwd()
	if path, err := filePathInput(initial); err == nil {
		if info, e := os.Stat(path); e == nil {
			if info.IsDir() {
				directory = path
			} else {
				directory = filepath.Dir(path)
			}
		}
	}
	form := tview.NewForm()
	field := tview.NewInputField().SetLabel("Directory ").SetText(directory)
	entries := tview.NewDropDown().SetLabel("Files ")
	notice := tview.NewTextView()
	var paths []string
	refresh := func() {
		path, err := filePathInput(field.GetText())
		if err != nil {
			notice.SetText(clean(err.Error()))
			return
		}
		path, err = filepath.Abs(path)
		if err != nil {
			notice.SetText(clean(err.Error()))
			return
		}
		items, err := os.ReadDir(path)
		if err != nil {
			notice.SetText(clean(err.Error()))
			return
		}
		directory = path
		paths = nil
		names := []string{}
		for _, dirs := range []bool{true, false} {
			for _, item := range items {
				if item.IsDir() != dirs {
					continue
				}
				label := item.Name()
				if dirs {
					label += "/"
				}
				names = append(names, tview.Escape(clean(label)))
				paths = append(paths, filepath.Join(path, item.Name()))
			}
		}
		entries.SetOptions(names, nil)
		if len(paths) > 0 {
			entries.SetCurrentOption(0)
		}
		notice.SetText("Choose a folder to open it, or a file to attach. Nothing uploads until you confirm.")
	}
	form.AddFormItem(field).AddFormItem(entries).AddTextView("", "", 54, 3, false, false)
	notice = form.GetFormItem(2).(*tview.TextView)
	form.AddButton("Open", func() {
		index, _ := entries.GetCurrentOption()
		if index < 0 || index >= len(paths) {
			return
		}
		path := paths[index]
		info, err := os.Stat(path)
		if err != nil {
			notice.SetText(clean(err.Error()))
			return
		}
		if info.IsDir() {
			field.SetText(path)
			refresh()
			return
		}
		if !info.Mode().IsRegular() {
			notice.SetText("Choose a regular file")
			return
		}
		choose(path)
	}).AddButton("Load directory", refresh).AddButton("Up", func() { field.SetText(filepath.Dir(directory)); refresh() }).AddButton("Cancel", cancel)
	form.SetCancelFunc(cancel)
	field.SetDoneFunc(func(_ tcell.Key) { refresh() })
	refresh()
	a.modal("Choose file", form)
}
