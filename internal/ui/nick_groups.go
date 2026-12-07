package ui

import (
	"fmt"
	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/irc"
	"image/color"
	"strings"
)

type nickRow struct {
	Header      string
	Count, Slot int
	Member      irc.Member
}

// Keep all modes in the roster, but display only the strongest privilege.
func highestNickPrefix(prefix string) string { return core.HighestPrefix(prefix) }

func groupedNickRows(members []irc.Member, grouped bool) []nickRow {
	if !grouped {
		rows := make([]nickRow, 0, len(members))
		for _, m := range members {
			rows = append(rows, nickRow{Member: m})
		}
		return rows
	}
	symbols := []string{"~", "&", "@", "%", "+", ""}
	names := []string{"Owners", "Admins", "Operators", "Half-Op", "Voiced", "Users"}
	slots := []int{1, 4, 2, 6, 3, -1}
	groups := make([][]irc.Member, 6)
	for _, m := range members {
		rank := 5
		for i, s := range symbols[:5] {
			if highestNickPrefix(m.Prefix) == s {
				rank = i
				break
			}
		}
		groups[rank] = append(groups[rank], m)
	}
	rows := []nickRow{}
	for i, group := range groups {
		if len(group) == 0 {
			continue
		}
		rows = append(rows, nickRow{Header: names[i], Count: len(group), Slot: slots[i]})
		for _, m := range group {
			rows = append(rows, nickRow{Member: m})
		}
	}
	return rows
}
func nickRankColor(slot int) color.Color {
	if slot < 0 {
		return muted
	}
	if contrast(activePalette.Background, color.NRGBA{255, 255, 255, 255}) > contrast(activePalette.Background, color.NRGBA{0, 0, 0, 255}) {
		slot += 8
	}
	return readable(activePalette.ANSI[slot])
}
func (v *view) updateNickRow(i int, tag *nickTag) {
	if i >= len(v.nickRows) {
		return
	}
	row := v.nickRows[i]
	if row.Header != "" {
		tag.header = true
		tag.set("", fmt.Sprintf("%s (%d)", strings.ToUpper(row.Header), row.Count))
		tag.text.Color = nickRankColor(row.Slot)
		tag.Refresh()
		return
	}
	tag.header = false
	m := row.Member
	prefix := highestNickPrefix(m.Prefix)
	// Coloured rank symbol, a space, then the name; unranked users keep a blank
	// symbol column so every name starts at the same place.
	symbol := prefix
	if symbol == "" {
		symbol = " "
	}
	label := symbol + " " + m.Nick
	if v.roster.Same(m.Nick, v.nick) {
		label += " (you)"
	}
	if m.Away {
		label += " (away)"
	}
	tag.set(m.Nick, label)
	if !v.colorNicklist {
		tag.text.Color = foreground
	}
	if m.Away {
		tag.text.Color = readable(mix(color.NRGBAModel.Convert(tag.text.Color).(color.NRGBA), activePalette.Background, .35))
	}
	tag.prefix = symbol
	tag.prefixText.Color = nickRankColor(memberRankSlot(prefix))
	tag.Refresh()
}

func memberRankSlot(prefix string) int {
	switch {
	case len(prefix) == 0:
		return -1
	case prefix[0] == '~':
		return 1
	case prefix[0] == '&':
		return 4
	case prefix[0] == '@':
		return 2
	case prefix[0] == '%':
		return 6
	case prefix[0] == '+':
		return 3
	}
	return -1
}
