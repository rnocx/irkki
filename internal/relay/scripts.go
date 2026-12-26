package relay

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"unicode"
)

// Script describes a script already running in WeeChat. It is separate from
// Irkki's local registry and never contains install or execution instructions.
type Script struct{ Name, Version, Description, Author, License string }

func LoadedScripts(s Session) ([]Script, error) {
	r, err := s.Request("GET /api/scripts", nil)
	if err != nil {
		return nil, err
	}
	var scripts []Script
	if len(r.Body) > 1<<20 || json.Unmarshal(r.Body, &scripts) != nil || scripts == nil || len(scripts) > 4096 {
		return nil, errors.New("invalid WeeChat script list")
	}
	for i := range scripts {
		item := &scripts[i]
		for _, field := range []*string{&item.Name, &item.Version, &item.Description, &item.Author, &item.License} {
			*field = strings.TrimSpace(strings.Map(func(r rune) rune {
				if unicode.IsControl(r) {
					return ' '
				}
				return r
			}, *field))
		}
		if item.Name == "" {
			return nil, errors.New("missing WeeChat script name")
		}
	}
	sort.SliceStable(scripts, func(i, j int) bool { return strings.ToLower(scripts[i].Name) < strings.ToLower(scripts[j].Name) })
	return scripts, nil
}

// ScriptCommand uses WeeChat's language plugin so locally installed scripts
// outside the script repository can also be controlled by their registered name.
func (s Script) ScriptCommand(op string) (string, error) {
	i := strings.LastIndexByte(s.Name, '.')
	if i <= 0 || !serverName.MatchString(s.Name) {
		return "", errors.New("unsupported WeeChat script name")
	}
	lang := map[string]string{"py": "python", "lua": "lua", "pl": "perl", "rb": "ruby", "scm": "guile", "tcl": "tcl", "js": "javascript", "php": "php"}[s.Name[i+1:]]
	name := s.Name[:i]
	if lang == "" || strings.HasSuffix(name, ".") {
		return "", errors.New("unsupported WeeChat script language")
	}
	switch op {
	case "Reload", "Unload":
		return "/" + lang + " " + strings.ToLower(op) + " " + name, nil
	case "Options":
		return "/fset plugins.var." + lang + "." + name + ".*", nil
	}
	return "", errors.New("unsupported script action")
}

func (s Script) Execute(client Session, id ID, op string) error {
	cmd, err := s.ScriptCommand(op)
	if err != nil {
		return err
	}
	current, err := LoadedScripts(client)
	if err != nil {
		return err
	}
	for _, row := range current {
		if row == s {
			return client.Input(id, cmd)
		}
	}
	return errors.New("script changed or unloaded in WeeChat. Refresh the list")
}
