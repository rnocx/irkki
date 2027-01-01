//go:build cgo && !ci

package gioui

import (
	"strings"

	"github.com/rnocx/irkki/internal/core"
)

// splitList splits a comma or line separated list, dropping blanks.
func splitList(text string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == '\n' }) {
		if w = strings.TrimSpace(w); w != "" {
			out = append(out, w)
		}
	}
	return out
}

// openHighlightWords edits the extra words that count as a mention and the
// nicks or masks to ignore. Both live in config.toml, shared with the terminal
// client.
func (a *App) openHighlightWords() {
	words := textRow("Highlight words", "extra words that count as a mention, comma separated", false, strings.Join(a.mgr.Prefs.HighlightWords, ", "))
	ignores := textRow("Ignored nicks / masks", "nick or nick!user@host masks, comma separated", false, strings.Join(a.mgr.Prefs.IgnoreRules, ", "))
	d := &dialogState{title: "Highlights and ignores", width: 620, rows: []*dlgRow{words, ignores}}
	d.paras = []string{"Your own nickname always highlights. Ignored people's messages are not shown, counted or alerted."}
	d.actions = []*dlgAction{
		{label: "Cancel", run: a.closeDialog},
		{label: "Save", primary: true, run: func() {
			w := splitList(words.ed.Text())
			var rules []string
			for _, r := range splitList(ignores.ed.Text()) {
				if len(r) > 128 || len(rules) >= 100 {
					d.err = "An ignore rule is longer than 128 characters or there are more than 100."
					return
				}
				rules = append(rules, r)
			}
			a.mgr.Prefs.HighlightWords, a.mgr.Prefs.IgnoreRules = w, rules
			for _, n := range a.networks() {
				n.State.HighlightWords = append([]string(nil), w...)
			}
			if a.mgr.Persist {
				a.saves.add(func() {
					_ = core.UpdateConfig(func(cfg *core.Config) error {
						cfg.HighlightKeywords = append([]string(nil), w...)
						cfg.IgnoreRules = append([]string(nil), rules...)
						return nil
					})
				})
			}
			a.closeDialog()
			a.setFlash("Highlights and ignores saved")
		}},
	}
	a.openDialog(d)
}
